package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/zalando/go-keyring"
)

// Gemini 直连：没有图片素材时，用文字出配图和镜头。
//
// 两个接口都是一次请求直接返回文件内容，没有任务号可以事后取回，
// 所以提交后绝不自动重试 —— 断线时对方可能已经计费。

const (
	geminiAccount    = "gemini"
	geminiImageModel = "gemini-nano-banana-3"
	geminiVideoModel = "gemini-omni-1.2-flash"
	geminiTextModel  = "gemini-flash-latest"
	geminiVideoUSD   = 0.07 // 720p 每秒官方价，只用来估算
	geminiMinSecs    = 3
	geminiMaxSecs    = 15
	geminiMaxBody    = 256 << 20
)

// geminiAPI 测试里换成本机地址。
var geminiAPI = "https://generativelanguage.googleapis.com/v1beta"

func (e *Engine) geminiKey() (string, error) {
	key, err := e.secrets().Get(aiKeyService, geminiAccount)
	if err != nil || key == "" {
		return "", errors.New("请先在「AI 设置」里填 Gemini API Key")
	}
	return key, nil
}

// HasGeminiKey 界面据此决定能不能用文字出图、出镜头。
func (e *Engine) HasGeminiKey() bool {
	_, err := e.geminiKey()
	return err == nil
}

// SaveGeminiKey 先验证再存进系统钥匙串。验证只读模型列表，不计费。
func (e *Engine) SaveGeminiKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("请填写 Gemini API Key")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := e.geminiCall(ctx, key, http.MethodGet, "/models?pageSize=1", nil); err != nil {
		return err
	}
	if err := e.secrets().Set(aiKeyService, geminiAccount, key); err != nil {
		return errors.New("系统钥匙串保存失败，密钥没有保存")
	}
	return nil
}

// ClearGeminiKey 从系统钥匙串移除。
func (e *Engine) ClearGeminiKey() error {
	if err := e.secrets().Delete(aiKeyService, geminiAccount); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return errors.New("无法移除钥匙串密钥")
	}
	return nil
}

func (e *Engine) geminiCall(ctx context.Context, key, method, path string, body any) ([]byte, error) {
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, geminiAPI+path, payload)
	if err != nil {
		return nil, errors.New("无法创建 Gemini 请求")
	}
	// 走请求头，不放进地址：地址会出现在报错和日志里。
	req.Header.Set("x-goog-api-key", key)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, ErrCanceled
		}
		return nil, errors.New("和 Gemini 的连接断了；如果是生成途中断的，可能已经计费")
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, geminiMaxBody))
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, ErrCanceled
		}
		return nil, errors.New("Gemini 的结果没有收完整，这次可能已经计费")
	}
	if resp.StatusCode == http.StatusOK {
		return data, nil
	}
	var fail struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(data, &fail)
	switch {
	case strings.Contains(fail.Error.Message, "API key"), resp.StatusCode == http.StatusUnauthorized:
		return nil, errors.New("Gemini 不认这个 API Key，请到「AI 设置」换一个")
	case resp.StatusCode == http.StatusPaymentRequired:
		return nil, errors.New("Gemini 余额用完了，请到 Google AI Studio 查看结算")
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, errors.New("Gemini 额度或频率到上限了，请稍后再试，或到 Google AI Studio 查看用量")
	}
	return nil, fmt.Errorf("Gemini 返回 HTTP %d：%s", resp.StatusCode, truncate(fail.Error.Message, 200))
}

// geminiGenerate 提交一次生成，返回第一份 kind（image / video）内容。
func (e *Engine) geminiGenerate(ctx context.Context, kind string, body map[string]any) ([]byte, string, error) {
	key, err := e.geminiKey()
	if err != nil {
		return nil, "", err
	}
	body["store"] = false // 不让对方留存提示词和结果
	raw, err := e.geminiCall(ctx, key, http.MethodPost, "/interactions", body)
	if err != nil {
		return nil, "", err
	}
	var out struct {
		Steps []struct {
			Content []struct {
				Type string `json:"type"`
				Data string `json:"data"`
				MIME string `json:"mime_type"`
			} `json:"content"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, "", errors.New("看不懂 Gemini 返回的内容")
	}
	for _, s := range out.Steps {
		for _, c := range s.Content {
			if c.Type != kind || c.Data == "" {
				continue
			}
			data, err := base64.StdEncoding.DecodeString(c.Data)
			if err != nil || !strings.HasPrefix(http.DetectContentType(data), kind+"/") {
				return nil, "", errors.New("Gemini 返回的文件是坏的")
			}
			return data, c.MIME, nil
		}
	}
	return nil, "", errors.New("Gemini 没有给出画面，可能是内容被拦下了，换个写法再试")
}

func lineImagePrompt(title, line string) string {
	p := "为短视频的一句旁白配一张画面，写实、主体明确、构图简洁。画面里不要出现任何文字、字幕、水印或标志。\n"
	if title != "" {
		p += "全片主题：" + title + "\n"
	}
	return p + "这句旁白：" + line
}

// lineImages 给每句话配一张图。同一句话在本项目里配过就直接用，不重复花钱；
// 有几张没出来时，已经出来的先入库，重做只补缺的。redo 为真时一定重新出图。
func (e *Engine) lineImages(ctx context.Context, projectID, title, ratio string, lines []string, redo bool) ([]*Asset, error) {
	if len(lines) == 0 || len(lines) > 8 {
		return nil, errors.New("请先写 1–8 句文案")
	}
	out := make([]*Asset, len(lines))
	errs := make([]error, len(lines))
	extra := func(a *Asset, k string) string { v, _ := a.GetExtra(k); return strOr(v, "") }
	existing := e.ListAssets(projectID)
	var wg sync.WaitGroup
	slots := make(chan struct{}, 3)
	for i, line := range lines {
		prompt := lineImagePrompt(title, line)
		for _, a := range existing {
			// 换过图的句子有好几张，取最新的一张。
			if !redo && extra(a, "geminiLine") == line && extra(a, "ratio") == ratio && (out[i] == nil || a.CreatedAt > out[i].CreatedAt) {
				out[i] = a
			}
		}
		if out[i] != nil {
			continue
		}
		wg.Add(1)
		go func(i int, line, prompt string) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			if ctx.Err() != nil {
				errs[i] = ErrCanceled
				return
			}
			data, mime, err := e.geminiGenerate(ctx, "image", map[string]any{
				"model": geminiImageModel, "input": []map[string]any{{"type": "text", "text": prompt}},
				"response_format": map[string]any{"type": "image", "mime_type": "image/png", "aspect_ratio": ratio, "image_size": "1K"},
			})
			if err == nil {
				out[i], err = e.store.AddAsset(projectID, "配图-"+truncate(line, 18)+".png", firstNonEmpty(mime, "image/png"), data, map[string]any{
					"source": "Gemini", "origin": "cloud", "engine": "Gemini · " + geminiImageModel, "model": geminiImageModel,
					"prompt": line, "geminiLine": line, "ratio": ratio})
			}
			errs[i] = err
		}(i, line, prompt)
	}
	wg.Wait()
	for i, err := range errs {
		if errors.Is(err, ErrCanceled) {
			return nil, ErrCanceled
		}
		if err != nil {
			return nil, fmt.Errorf("第 %d 句的配图没出来：%w", i+1, err)
		}
	}
	return out, nil
}

// LineImagesFor 按句子顺序返回已经配好的图，没有的留空串。只读，不生成。
func (e *Engine) LineImagesFor(projectID, ratio string, lines []string) []string {
	out := make([]string, len(lines))
	at := make([]string, len(lines))
	for _, a := range e.ListAssets(projectID) {
		p, _ := a.GetExtra("geminiLine")
		r, _ := a.GetExtra("ratio")
		for i, line := range lines {
			if strOr(r, "") == ratio && strOr(p, "") == line && a.CreatedAt >= at[i] {
				out[i], at[i] = a.ID, a.CreatedAt
			}
		}
	}
	return out
}

// TextShotInput 纯文字出一个镜头。
type TextShotInput struct {
	ProjectID string
	Action    string
	Ratio     string
	Duration  int
	// Line 非空表示这是给某句旁白配的画面，按这句话能找回来。
	Line string
	// StepID、StepLabel 一条任务里出好几个镜头时区分步骤。
	StepID, StepLabel string
}

// MakeTextShot 文字生成镜头（联网计费，不自动重试）。
func (e *Engine) MakeTextShot(ctx context.Context, input TextShotInput, progress ProgressFunc, report func(Step)) (*Asset, error) {
	if e.store == nil {
		return nil, errNoStore
	}
	action := strings.TrimSpace(input.Action)
	if action == "" {
		return nil, errors.New("请写清楚这个镜头里发生什么")
	}
	if utf8.RuneCountInString(action) > productShotMaxAction {
		return nil, fmt.Errorf("镜头描述不超过 %d 字", productShotMaxAction)
	}
	if _, ok := ProductLayouts[input.Ratio]; !ok {
		return nil, errors.New("画幅只支持 9:16 或 16:9")
	}
	if input.Duration < geminiMinSecs || input.Duration > geminiMaxSecs {
		return nil, fmt.Errorf("镜头时长须在 %d 到 %d 秒之间", geminiMinSecs, geminiMaxSecs)
	}
	if _, err := e.store.Project(input.ProjectID); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	step := Step{ID: firstNonEmpty(input.StepID, "video"), Label: firstNonEmpty(input.StepLabel, "生成镜头"), Status: "running", Origin: "cloud-paid", Engine: geminiVideoModel,
		Detail: fmt.Sprintf("%d 秒 · %s · 720p", input.Duration, input.Ratio)}
	report(step)
	progress("Gemini 正在生成镜头，通常一分钟左右")
	data, mime, err := e.geminiGenerate(ctx, "video", map[string]any{
		"model": geminiVideoModel, "input": action + "\n画面里不要出现字幕、文字或水印。",
		"response_format": map[string]any{"type": "video", "aspect_ratio": input.Ratio, "resolution": "720p", "duration": fmt.Sprintf("%ds", input.Duration)},
	})
	var asset *Asset
	if err == nil {
		extra := map[string]any{
			"source": "Gemini", "origin": "cloud", "engine": "Gemini · " + geminiVideoModel, "model": geminiVideoModel,
			"duration": input.Duration, "ratio": input.Ratio, "prompt": action, "script": action}
		if input.Line != "" {
			extra["clipLine"], extra["clipFrom"] = input.Line, clipFromAI
		}
		asset, err = e.store.AddAsset(input.ProjectID, "镜头-"+truncate(firstNonEmpty(input.Line, action), 18)+".mp4", mimeOrVideo(mime), data, extra)
	}
	if err != nil {
		step.Status, step.Error = "failed", Redact(err.Error())
		if errors.Is(err, ErrCanceled) {
			step.Status, step.Error = "canceled", ""
		}
		report(step)
		return nil, err
	}
	step.Status, step.AssetID = "done", asset.ID
	report(step)
	return asset, nil
}

// MakeLineShots 给每句旁白生成一个镜头（按秒计费）。做过的直接用；
// 中途失败时已经出来的都留着，再点一次只补缺的。
func (e *Engine) MakeLineShots(ctx context.Context, projectID, ratio string, lines []string, redo bool, progress ProgressFunc, report func(Step)) (string, error) {
	if len(lines) == 0 || len(lines) > productFilmMaxClips {
		return "", fmt.Errorf("请写 1–%d 句文案", productFilmMaxClips)
	}
	ids := make([]string, len(lines))
	if !redo {
		ids = e.LineClipsFor(projectID, clipFromAI, ratio, lines)
	}
	for i, line := range lines {
		if ids[i] != "" {
			continue
		}
		asset, err := e.MakeTextShot(ctx, TextShotInput{ProjectID: projectID, Ratio: ratio, Line: line, Duration: lineShotSeconds(line),
			StepID: fmt.Sprintf("shot-%d", i), StepLabel: fmt.Sprintf("生成画面 %d/%d", i+1, len(lines)),
			Action: "为短视频的一句旁白拍一个写实镜头：主体明确，有自然的动作，镜头平稳，不要有人对着镜头说话。这句旁白是：" + line,
		}, func(string) { progress(fmt.Sprintf("Gemini 正在生成第 %d/%d 句的画面…", i+1, len(lines))) }, report)
		if err != nil {
			if errors.Is(err, ErrCanceled) {
				return "", err
			}
			return "", fmt.Errorf("第 %d 句：%w", i+1, err)
		}
		ids[i] = asset.ID
	}
	return ids[0], nil
}

// lineShotSeconds 念完这句要几秒，就生成几秒：多一秒就多花一秒的钱。
func lineShotSeconds(line string) int {
	secs := int(float64(utf8.RuneCountInString(line))/speechRunesPerSec + 2.5)
	return max(geminiMinSecs, min(geminiMaxSecs, secs))
}
