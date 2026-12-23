package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zalando/go-keyring"
)

// 实拍素材：按每句话从 Pexels 找一段视频。免费，可商用，不强制署名，
// 但它的接口规则要求界面上给出 Pexels 链接，所以作者和来源页一起存下来。

const (
	pexelsAccount  = "pexels"
	stockMaxFile   = 120 << 20
	stockIdleSecs  = 4.0 // 没有旁白时每段实拍留多久
	stockTailExtra = 0.35
)

// pexelsAPI、stockFileHost 测试里换成本机。
var (
	pexelsAPI     = "https://api.pexels.com/v1"
	stockFileHost = func(u *url.URL) bool {
		return u.Scheme == "https" && (u.Host == "pexels.com" || strings.HasSuffix(u.Host, ".pexels.com"))
	}
)

type stockVideo struct {
	ID       int64  `json:"id"`
	URL      string `json:"url"`
	Duration int    `json:"duration"`
	User     struct {
		Name string `json:"name"`
	} `json:"user"`
	Files []struct {
		Type   string `json:"file_type"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
		Link   string `json:"link"`
	} `json:"video_files"`
}

// file 挑短边最接近 1080 的 MP4；低于 720 的放大会糊，不要。
func (v stockVideo) file() string {
	best, link := 1<<30, ""
	for _, f := range v.Files {
		side := min(f.Width, f.Height)
		if f.Type != "video/mp4" || side < 720 {
			continue
		}
		if gap := max(side-1080, 1080-side); gap < best {
			best, link = gap, f.Link
		}
	}
	return link
}

func (e *Engine) pexelsKey() (string, error) {
	key, err := e.secrets().Get(aiKeyService, pexelsAccount)
	if err != nil || key == "" {
		return "", errors.New("请先在「AI 设置」里填 Pexels API Key，免费申请")
	}
	return key, nil
}

// HasPexelsKey 界面据此提示。
func (e *Engine) HasPexelsKey() bool { _, err := e.pexelsKey(); return err == nil }

// SavePexelsKey 先搜一次验证，再存进系统钥匙串。
func (e *Engine) SavePexelsKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("请填写 Pexels API Key")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := searchStock(ctx, key, "city", "9:16"); err != nil {
		return err
	}
	if err := e.secrets().Set(aiKeyService, pexelsAccount, key); err != nil {
		return errors.New("系统钥匙串保存失败，密钥没有保存")
	}
	return nil
}

// ClearPexelsKey 从系统钥匙串移除。
func (e *Engine) ClearPexelsKey() error {
	if err := e.secrets().Delete(aiKeyService, pexelsAccount); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return errors.New("无法移除钥匙串密钥")
	}
	return nil
}

func searchStock(ctx context.Context, key, query, ratio string) ([]stockVideo, error) {
	q := url.Values{"query": {query}, "per_page": {"30"}, "orientation": {"portrait"}}
	if ratio == "16:9" {
		q.Set("orientation", "landscape")
	}
	for _, r := range query {
		if r >= 0x4e00 && r <= 0x9fff {
			q.Set("locale", "zh-CN")
			break
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pexelsAPI+"/videos/search?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, ErrCanceled
		}
		return nil, errors.New("连不上 Pexels，请检查网络")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, errors.New("Pexels 不认这个 API Key")
	case http.StatusTooManyRequests:
		return nil, errors.New("Pexels 免费次数用完了（每小时 200 次），请过一会儿再试")
	default:
		return nil, fmt.Errorf("Pexels 返回 HTTP %d", resp.StatusCode)
	}
	var out struct {
		Videos []stockVideo `json:"videos"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&out); err != nil {
		return nil, errors.New("看不懂 Pexels 返回的内容")
	}
	return out.Videos, nil
}

const stockQueryInstruction = `为短视频旁白的每一句，想一个在英文素材库里搜实拍视频用的关键词。2 至 4 个英文单词，写看得见的人、动作或场景，不写抽象概念；同一条片子前后画面要像一个故事，不要重复。只返回 JSON：{"queries":["..."]}，数量和句子完全一致，不要 Markdown。`

// stockQueries 把句子换成搜得到画面的关键词。模型不可用时直接拿原句去搜，
// 找得差一点，但不该因此做不下去。
func (e *Engine) stockQueries(ctx context.Context, lines []string) []string {
	data, _ := json.Marshal(lines)
	text, _, _, err := e.writeText(ctx, stockQueryInstruction, string(data))
	if err == nil {
		var out struct {
			Queries []string `json:"queries"`
		}
		text = strings.TrimSpace(text)
		text = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(text, "```json"), "```"), "```")
		if json.Unmarshal([]byte(text), &out) == nil && len(out.Queries) == len(lines) {
			return out.Queries
		}
	}
	return lines
}

func extraString(a *Asset, key string) string { v, _ := a.GetExtra(key); return strOr(v, "") }

// 画面镜头的两种来源。
const (
	clipFromStock = "stock"
	clipFromAI    = "ai"
)

// LineClipsFor 按句子顺序返回某种来源已经备好的镜头，没有的留空串。只读。
func (e *Engine) LineClipsFor(projectID, from, ratio string, lines []string) []string {
	out, at := make([]string, len(lines)), make([]string, len(lines))
	for _, a := range e.ListAssets(projectID) {
		for i, line := range lines {
			if extraString(a, "clipLine") == line && extraString(a, "clipFrom") == from && extraString(a, "ratio") == ratio && a.CreatedAt >= at[i] {
				out[i], at[i] = a.ID, a.CreatedAt
			}
		}
	}
	return out
}

// FindStockClips 给每句话找一段实拍。找过的直接用；redo 为真时换一段没用过的。
func (e *Engine) FindStockClips(ctx context.Context, projectID, ratio string, lines []string, redo bool, progress ProgressFunc, report func(Step)) (string, error) {
	if e.store == nil {
		return "", errNoStore
	}
	if _, ok := ProductLayouts[ratio]; !ok {
		return "", errors.New("画幅只支持 9:16 或 16:9")
	}
	if len(lines) == 0 || len(lines) > productFilmMaxClips {
		return "", fmt.Errorf("请写 1–%d 句文案", productFilmMaxClips)
	}
	key, err := e.pexelsKey()
	if err != nil {
		return "", err
	}
	ids := make([]string, len(lines))
	if !redo {
		ids = e.LineClipsFor(projectID, clipFromStock, ratio, lines)
	}
	used := map[string]bool{}
	for _, a := range e.ListAssets(projectID) {
		if id := extraString(a, "stockId"); id != "" {
			used[id] = true
		}
	}
	var queries []string
	for i, line := range lines {
		if ids[i] != "" {
			continue
		}
		if queries == nil {
			progress("正在想每句话该配什么画面…")
			queries = e.stockQueries(ctx, lines)
		}
		step := Step{ID: fmt.Sprintf("stock-%d", i), Label: fmt.Sprintf("找实拍 %d/%d", i+1, len(lines)), Status: "running", Origin: "free-online", Engine: "Pexels", Detail: queries[i]}
		report(step)
		progress(fmt.Sprintf("正在找第 %d/%d 句的实拍素材…", i+1, len(lines)))
		id, err := e.findStockClip(ctx, key, projectID, ratio, line, queries[i], used)
		if err != nil {
			step.Status, step.Error = "failed", Redact(err.Error())
			if errors.Is(err, ErrCanceled) {
				step.Status, step.Error = "canceled", ""
				report(step)
				return "", err
			}
			report(step)
			return "", fmt.Errorf("第 %d 句：%w", i+1, err)
		}
		ids[i] = id
		step.Status, step.AssetID = "done", id
		report(step)
	}
	return ids[0], nil
}

func (e *Engine) findStockClip(ctx context.Context, key, projectID, ratio, line, query string, used map[string]bool) (string, error) {
	videos, err := searchStock(ctx, key, query, ratio)
	if err != nil {
		return "", err
	}
	// 念不完就要拉伸或截断旁白，所以太短的不要；估时留一秒半余量。
	need := float64(utf8.RuneCountInString(line))/speechRunesPerSec + 1.5
	for _, v := range videos {
		id, link := strconv.FormatInt(v.ID, 10), v.file()
		if used[id] || link == "" || float64(v.Duration) < need {
			continue
		}
		data, err := downloadStock(ctx, link)
		if errors.Is(err, ErrCanceled) {
			return "", err
		}
		if err != nil {
			continue // 这一段下不来就换下一段，免费，不怕重试
		}
		used[id] = true
		asset, err := e.store.AddAsset(projectID, "实拍-"+truncate(line, 18)+".mp4", "video/mp4", data, map[string]any{
			"source": "Pexels", "origin": "import", "engine": "Pexels 实拍", "stockId": id, "clipLine": line, "stockQuery": query, "clipFrom": clipFromStock,
			"ratio": ratio, "duration": v.Duration, "author": v.User.Name, "sourcePage": v.URL})
		if err != nil {
			return "", err
		}
		return asset.ID, nil
	}
	return "", fmt.Errorf("没找到合适的实拍（搜的是「%s」），把这句写得更具体一点再试", query)
}

func downloadStock(ctx context.Context, link string) ([]byte, error) {
	u, err := url.Parse(link)
	if err != nil || !stockFileHost(u) {
		return nil, errors.New("素材地址不对")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, ErrCanceled
		}
		return nil, errors.New("素材下载失败")
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, stockMaxFile+1))
	if errors.Is(ctx.Err(), context.Canceled) {
		return nil, ErrCanceled
	}
	if err != nil || resp.StatusCode != http.StatusOK || len(data) > stockMaxFile || !strings.HasPrefix(http.DetectContentType(data), "video/") {
		return nil, errors.New("素材下载失败")
	}
	return data, nil
}
