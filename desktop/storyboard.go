package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

// Storyboard is editable data for the existing renderer, never executable shell/JS.
type Storyboard struct {
	Title    string   `json:"title"`
	Subtitle string   `json:"subtitle"`
	Ratio    string   `json:"ratio"`
	Lines    []string `json:"lines"`
	// Openings 可以替换第一句的其他开头；Facts 发布前要人核实的说法。都可以没有。
	Openings []string `json:"openings,omitempty"`
	Facts    []string `json:"facts,omitempty"`
}

func validateStoryboard(p Storyboard) error {
	if p.Ratio != "9:16" && p.Ratio != "16:9" {
		return errors.New("分镜画幅只支持 9:16 或 16:9")
	}
	if utf8.RuneCountInString(p.Title) > 40 || utf8.RuneCountInString(p.Subtitle) > 40 {
		return errors.New("标题与副标题最多 40 字")
	}
	if len(p.Lines) < 1 || len(p.Lines) > 8 {
		return errors.New("分镜须有 1 至 8 句介绍词")
	}
	for _, line := range p.Lines {
		if strings.TrimSpace(line) == "" || utf8.RuneCountInString(line) > 80 {
			return errors.New("每句介绍词须为 1 至 80 字")
		}
	}
	return nil
}
func parseStoryboard(text string) (Storyboard, error) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```") {
		if i := strings.Index(text, "\n"); i >= 0 {
			text = text[i+1:]
			text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), "```"))
		}
	}
	var p Storyboard
	if err := json.Unmarshal([]byte(text), &p); err != nil {
		return p, errors.New("分镜不是有效 JSON，请检查 title、subtitle、ratio、lines")
	}
	return p, validateStoryboard(p)
}

const storyboardInstruction = `你是短视频编剧，为中文配音口播写稿。只返回一个 JSON 对象，不要 Markdown：{"title":"40字以内标题","subtitle":"40字以内副标题，可为空串","ratio":"9:16","lines":["每句1至80字，1至8句"],"openings":["另外2个可替换第一句的开头"],"facts":["稿子里需要人核实的具体说法"]}。ratio 只能是 9:16 或 16:9。禁止返回代码、文件路径、命令或其他字段。
写法：
1. 整条只讲一件事，默认 5 至 7 句，念完 20 至 40 秒；用户指定长度时照用户的。
2. 第一句直接给结果、反常识的事实或具体的问题，不打招呼、不预告。openings 里的开头要换不同的角度，并且接得上第二句。
3. 每句 10 至 30 字，说人话，念得顺；每句都要能配出一个具体画面，不写空泛的感慨。
4. 前后句要有推进，最后一句给结论或可以照做的动作，不写「点赞关注」。
5. 不编造数字、案例、引语和产品功能。用户没给、你又拿不准的，不写；写了的具体数字和事实都列进 facts。
6. 不用「最佳」「第一」「国家级」这类绝对化广告词。`

const scriptReviewInstruction = `你是短视频审稿人。下面是一份 JSON 稿子和用户的原始要求。逐项挑毛病并直接改好：第一句三秒内抓不抓人；有没有哪句删掉也不影响；有没有书面腔、套话、排比；每句能不能配出具体画面；句子之间有没有推进；有没有编造或拿不准的事实（删掉或改稳妥）；openings 是否接得上第二句。
硬要求：每句不超过 30 字，超过就拆成两句或删字，总共不超过 8 句；用户没给的数字、时长、比例一律删掉，换成不带数字的说法；留下来的每一条因果或科学说法都要用大白话写进 facts。
只返回改好后的完整 JSON，字段和格式与原稿完全一致，不要解释，不要 Markdown。`

// writeText 让模型写一段文字。填了 Gemini Key 就用 Gemini，否则走当前的模型服务。
// 返回正文、请求的模型、实际回执的模型。
func (e *Engine) writeText(ctx context.Context, system, user string) (text, requested, actual string, err error) {
	if key, kerr := e.geminiKey(); kerr == nil {
		ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		data, err := e.geminiCall(ctx, key, http.MethodPost, "/models/"+geminiTextModel+":generateContent", map[string]any{
			"systemInstruction": map[string]any{"parts": []any{map[string]any{"text": system}}},
			"contents":          []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": user}}}},
			"generationConfig":  map[string]any{"responseMimeType": "application/json"},
		})
		if err != nil {
			return "", geminiTextModel, "unknown", err
		}
		var out struct {
			ModelVersion string `json:"modelVersion"`
			Candidates   []struct {
				Content struct {
					Parts []struct {
						Text    string `json:"text"`
						Thought bool   `json:"thought"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		if json.Unmarshal(data, &out) == nil && len(out.Candidates) > 0 {
			for _, p := range out.Candidates[0].Content.Parts {
				if !p.Thought {
					text += p.Text
				}
			}
		}
		if text == "" {
			return "", geminiTextModel, firstNonEmpty(out.ModelVersion, "unknown"), errors.New("Gemini 没有写出内容，换个说法再试")
		}
		return text, geminiTextModel, firstNonEmpty(out.ModelVersion, "unknown"), nil
	}
	// 请求按当前提供方路由：MUSE AV 中台或直连服务。
	data, c, err := e.providerRequest(ctx, http.MethodPost, "/chat/completions", map[string]any{
		"messages": []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": user}}, "stream": false})
	if err != nil {
		return "", c.Model, "unknown", err
	}
	var response struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(data, &response) != nil || len(response.Choices) == 0 {
		return "", c.Model, "unknown", errors.New("模型响应缺少 choices/message/content")
	}
	return response.Choices[0].Message.Content, c.Model, firstNonEmpty(response.Model, "unknown"), nil
}

func (e *Engine) generateStoryboard(ctx context.Context, job *Job, progress func(string, map[string]any), report func(Step)) (string, error) {
	prompt, _ := job.Input["prompt"].(string)
	if strings.TrimSpace(prompt) == "" || utf8.RuneCountInString(prompt) > 4000 {
		return "", errors.New("生成要求须为 1 至 4000 字")
	}
	progress("正在写稿（可能计费）", nil)
	report(Step{ID: "ai-plan", Label: "写稿", Status: "running", Origin: "cloud-paid"})
	text, requested, actual, err := e.writeText(ctx, e.systemInstruction(ctx, job), prompt)
	progress("正在检查稿子", map[string]any{"requestedModel": requested, "actualModel": actual})
	if err != nil {
		return "", err
	}
	p, err := parseStoryboard(text)
	if err != nil {
		return "", err
	}
	report(Step{ID: "ai-plan", Label: "写稿", Status: "done", Detail: fmt.Sprintf("%d 句 · 请求 %s · 回执 %s", len(p.Lines), requested, actual)})

	// 审稿改坏了或没改成，就用第一稿：第一稿已经花了钱，也是能用的。
	review := Step{ID: "ai-review", Label: "审稿修改", Status: "running", Origin: "cloud-paid"}
	report(review)
	progress("正在挑毛病、改稿", nil)
	draft, _ := json.Marshal(p)
	text, _, _, rerr := e.writeText(ctx, scriptReviewInstruction, "用户要求：\n"+prompt+"\n\n稿子：\n"+string(draft))
	if ctx.Err() != nil {
		return "", ErrCanceled
	}
	var better Storyboard
	if rerr == nil {
		better, rerr = parseStoryboard(text)
	}
	if rerr != nil {
		review.Status, review.Detail = "done", "没改成，用的是第一稿"
	} else {
		changed := 0
		for i, l := range better.Lines {
			if i >= len(p.Lines) || p.Lines[i] != l {
				changed++
			}
		}
		p = better
		review.Status, review.Detail = "done", fmt.Sprintf("改了 %d 句", changed)
	}
	report(review)
	encoded, _ := json.MarshalIndent(p, "", "  ")
	progress("稿子好了，等你看过再制作", nil)
	asset, err := e.store.AddAsset(job.ProjectID, "分镜 · "+p.Title+".json", "application/json", encoded, map[string]any{"source": "AI 分镜", "origin": "cloud", "prompt": prompt, "requestedModel": requested, "actualModel": actual})
	if err != nil {
		return "", err
	}
	return asset.ID, nil
}
func (e *Engine) ReadStoryboard(projectID, assetID string) (Storyboard, error) {
	if e.store == nil {
		return Storyboard{}, errNoStore
	}
	a, err := e.store.Asset(assetID, projectID)
	if err != nil {
		return Storyboard{}, err
	}
	if a.MIME != "application/json" {
		return Storyboard{}, errors.New("请选择分镜记录")
	}
	data, err := os.ReadFile(e.store.Path(a))
	if err != nil {
		return Storyboard{}, errors.New("无法读取分镜")
	}
	return parseStoryboard(string(data))
}
