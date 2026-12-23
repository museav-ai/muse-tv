package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// 减少废片的两道检查：开工前查文案、素材、流程；出片后查成片本身。
// 都在本机做，不联网、不花钱。

// CheckItem 一条开工前检查结果。
type CheckItem struct {
	Area  string `json:"area"`  // 文案 / 素材 / 流程
	Level string `json:"level"` // ok / warn（建议改） / block（不改做不了）
	Text  string `json:"text"`
}

const (
	speechRunesPerSec = 4.5 // 中文口播的常见语速，只用来估时长
	minImageShortSide = 720
)

var (
	weakOpenings = []string{"大家好", "哈喽", "hello", "今天给大家", "今天我们", "今天来", "欢迎来到"}
	// 广告法明确不让用的绝对化说法，平台会限流或下架。
	bannedClaims = []string{"国家级", "最高级", "最佳", "全网第一", "全网最低", "销量第一", "100%有效", "绝对有效", "永久有效", "根治"}
	onScreenText = regexp.MustCompile(`[¥￥$]\s*\d|\d+\s*元|字幕|标题写|写着|限时|打折|[0-9.]+折`)
)

type checklist struct{ items []CheckItem }

func (c *checklist) add(area, level, format string, args ...any) {
	c.items = append(c.items, CheckItem{area, level, fmt.Sprintf(format, args...)})
}

// finish 没有发现问题的方面补一条通过，让人看得出三样都查过。
func (c *checklist) finish(okText map[string]string) []CheckItem {
	out := []CheckItem{}
	for _, area := range []string{"文案", "素材", "流程"} {
		found := false
		for _, it := range c.items {
			if it.Area == area {
				out, found = append(out, it), true
			}
		}
		if !found && okText[area] != "" {
			out = append(out, CheckItem{area, "ok", okText[area]})
		}
	}
	return out
}

// CheckBeforeRun 开工前检查。只读，不改任何东西。
func (e *Engine) CheckBeforeRun(projectID string, input map[string]any) ([]CheckItem, error) {
	if e.store == nil {
		return nil, errNoStore
	}
	if _, err := e.store.Project(projectID); err != nil {
		return nil, err
	}
	kind := strOr(input["kind"], "")
	c := &checklist{}
	switch kind {
	case "product", "talk", "recommendation":
		in, err := productInputFromMap(input)
		if err != nil {
			return nil, err
		}
		in.ProjectID = projectID
		return e.checkLines(c, kind, in), nil
	case "stock-clips", "line-shots":
		lines := stringsFromAny(input["lines"])
		secs := c.copy(lines, productFilmLineMax)
		ready := "每句找一段实拍，免费，找好先给你看。"
		if kind == "stock-clips" {
			if !e.HasPexelsKey() {
				c.add("流程", "block", "用实拍视频，要先在「AI 设置」里填 Pexels API Key，免费申请。也可以改用 AI 配图。")
			}
		} else {
			paid := 0
			for i, id := range e.LineClipsFor(projectID, clipFromAI, strOr(input["ratio"], "9:16"), lines) {
				if id == "" {
					paid += lineShotSeconds(lines[i])
				}
			}
			ready = fmt.Sprintf("要生成 %d 秒画面，大约 %.1f 美元。", paid, float64(paid)*geminiVideoUSD)
			// 这是最贵的一种画面，花钱前一定让人看到总价。
			c.add("素材", "warn", "%s不想花这笔，改用 AI 配图或实拍视频。", ready)
			if !e.HasGeminiKey() {
				c.add("流程", "block", "先在「AI 设置」里填 Gemini API Key。")
			}
		}
		e.checkMachine(c, true)
		return c.finish(map[string]string{"文案": fmt.Sprintf("%d 句，大约 %.0f 秒。", len(lines), secs),
			"素材": ready, "流程": "都准备好了。"}), nil
	case "text-shot", "product-shot":
		return e.checkShot(c, kind, projectID, input), nil
	}
	return []CheckItem{}, nil
}

func (c *checklist) claims(text string) {
	for _, w := range bannedClaims {
		if strings.Contains(text, w) {
			c.add("文案", "warn", "用了「%s」，广告法不允许这类说法，平台可能限流。换成具体事实。", w)
		}
	}
}

// copy 查文案，返回估算时长（秒）。
func (c *checklist) copy(lines []string, maxRunes int) float64 {
	total, seen := 0, map[string]int{}
	for i, l := range lines {
		n := utf8.RuneCountInString(l)
		total += n
		switch {
		case n > maxRunes:
			c.add("文案", "block", "第 %d 句有 %d 字，最多 %d 字，拆成两句。", i+1, n, maxRunes)
		case n > 36:
			c.add("文案", "warn", "第 %d 句有 %d 字，同一个画面要停 %.0f 秒左右，拆开更好看。", i+1, n, float64(n)/speechRunesPerSec)
		}
		if first, dup := seen[l]; dup {
			c.add("文案", "warn", "第 %d 句和第 %d 句一样。", i+1, first)
		} else {
			seen[l] = i + 1
		}
		c.claims(l)
	}
	switch {
	case len(lines) == 0:
		c.add("文案", "block", "还没有文案，先写几句，一行一句。")
	case len(lines) > 8:
		c.add("文案", "block", "有 %d 句，最多 8 句。", len(lines))
	default:
		for _, w := range weakOpenings {
			if strings.HasPrefix(strings.ToLower(lines[0]), w) {
				c.add("文案", "warn", "第一句用「%s」开头，容易被划走。先说结果、问题或反常识的事。", w)
				break
			}
		}
	}
	secs := float64(total) / speechRunesPerSec
	if len(lines) > 0 && secs < 5 {
		c.add("文案", "warn", "整条大约只有 %.0f 秒，太短，讲不清一件事。", math.Max(1, secs))
	}
	if secs > 75 {
		c.add("文案", "warn", "整条大约 %.0f 秒，偏长，考虑拆成两条。", secs)
	}
	return secs
}

func (e *Engine) checkLines(c *checklist, kind string, in ProductInput) []CheckItem {
	lines := []string{}
	for _, l := range in.Lines {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	secs := c.copy(lines, 80)
	if strings.TrimSpace(in.Title) == "" {
		c.add("文案", "warn", "没有标题，画面上方会空着。")
	}

	ok := e.checkImages(c, in.ProjectID, in.AssetIDs)
	assetOK := ""
	switch {
	case ok == 0 && kind == "recommendation":
		c.add("素材", "block", "先选至少一张项目画面。")
	case len(in.AssetIDs) == 0 && in.AutoImages:
		assetOK = fmt.Sprintf("没选图，会按文案配 %d 张，先给你看，再合成。", len(lines))
	case len(in.AssetIDs) == 0:
		c.add("素材", "warn", "没有图片，每句都会是渐变底图，画面单调。")
	case ok < len(lines):
		c.add("素材", "warn", "%d 句只有 %d 张图，会重复出现。", len(lines), ok)
	default:
		assetOK = fmt.Sprintf("%d 张图，每句都有画面。", ok)
	}

	e.checkMachine(c, true)
	if in.AutoImages && len(in.AssetIDs) == 0 && !e.HasGeminiKey() {
		c.add("流程", "block", "要自动配图，先在「AI 设置」里填 Gemini API Key。")
	}
	for _, ch := range e.VoiceChannels() {
		if ch.ID == in.VoiceBackend && !ch.Ready {
			c.add("流程", "block", "%s现在用不了：%s", ch.Label, ch.Note)
		}
	}
	if in.BGMID != "" {
		if a, err := e.store.Asset(in.BGMID, in.ProjectID); err != nil || !fileExists(e.store.Path(a)) {
			c.add("流程", "block", "选的背景音乐找不到了，重新选一个。")
		}
	}
	return c.finish(map[string]string{
		"文案": fmt.Sprintf("%d 句，大约 %.0f 秒。", len(lines), secs),
		"素材": assetOK, "流程": "配音、渲染和合成都准备好了。",
	})
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// checkImages 返回能用的图片数。
func (e *Engine) checkImages(c *checklist, projectID string, ids []string) int {
	good := 0
	for _, id := range ids {
		a, err := e.store.Asset(id, projectID)
		if err != nil {
			c.add("素材", "block", "有一张选中的图不在这个项目里了，重新选。")
			continue
		}
		f, err := os.Open(e.store.Path(a))
		if err != nil {
			c.add("素材", "block", "「%s」的文件找不到了，换一张。", a.Name)
			continue
		}
		cfg, _, err := image.DecodeConfig(f)
		f.Close()
		good++
		// WebP 等格式这里读不出尺寸，不代表图坏了，不报。
		if err == nil && min(cfg.Width, cfg.Height) < minImageShortSide {
			c.add("素材", "warn", "「%s」只有 %d×%d，放大后会糊。", a.Name, cfg.Width, cfg.Height)
		}
	}
	return good
}

func (e *Engine) checkMachine(c *checklist, chrome bool) {
	if chrome && FindChrome() == "" {
		c.add("流程", "block", "没找到 Chrome，画面渲染不了，先装 Google Chrome。")
	}
	if _, err := exec.LookPath(mediaCommand("ffmpeg")); err != nil {
		c.add("流程", "block", "没找到合成工具 ffmpeg，成片合不出来。")
	}
}

func (e *Engine) checkShot(c *checklist, kind, projectID string, input map[string]any) []CheckItem {
	action := strings.TrimSpace(strOr(input["action"], ""))
	n := utf8.RuneCountInString(action)
	switch {
	case n == 0:
		c.add("文案", "block", "先写镜头描述。")
	case n < 15:
		c.add("文案", "warn", "描述只有 %d 个字，模型会自己发挥。写清楚：开头看到什么、发生什么、最后停在哪。", n)
	}
	if onScreenText.MatchString(action) {
		c.add("文案", "warn", "描述里有价格、促销或字幕，视频模型写字常写错。放到「做成片」的文案里。")
	}
	c.claims(action)
	assets := "这种做法不需要图片。"
	if kind == "product-shot" {
		ids := stringsFromAny(input["assetIds"])
		switch good := e.checkImages(c, projectID, ids); {
		case len(ids) == 0:
			c.add("素材", "block", "先选至少一张商品图。")
		case good == 1:
			c.add("素材", "warn", "只有一张商品图，模型看不到的面会自己编。最好补上侧面、背面。")
		}
		assets = fmt.Sprintf("%d 张商品图。", len(ids))
	} else if !e.HasGeminiKey() {
		c.add("流程", "block", "先在「AI 设置」里填 Gemini API Key。")
	}
	e.checkMachine(c, false)
	return c.finish(map[string]string{"文案": "描述够具体。", "素材": assets, "流程": "可以生成。这一步会计费。"})
}

var (
	meanVolume = regexp.MustCompile(`mean_volume:\s*(-?[\d.]+|-inf) dB`)
	blackSpan  = regexp.MustCompile(`black_start:([\d.]+) black_end:([\d.]+)`)
)

// inspectFilm 查成片本身。wantSound 为 false 时不查声音（用户就是要无声的）。
func inspectFilm(ctx context.Context, file string, wantW, wantH int, wantSecs float64, wantSound bool) ([]QualityCheck, error) {
	checks := []QualityCheck{}
	add := func(label, value string, passed bool) {
		checks = append(checks, QualityCheck{Label: label, Value: value, Passed: passed})
	}
	w, h, err := videoSize(ctx, file)
	if err != nil {
		return nil, err
	}
	add("画面尺寸", fmt.Sprintf("%d×%d", w, h), wantW == 0 || (w == wantW && h == wantH))
	secs, err := ProbeDuration(ctx, file)
	if err != nil {
		return nil, err
	}
	add("时长", fmt.Sprintf("%.1f 秒", secs), secs >= 1 && (wantSecs <= 0 || math.Abs(secs-wantSecs) <= 1))

	filters := []string{"-hide_banner", "-nostats", "-i", file, "-vf", "blackdetect=d=0.7:pic_th=0.995:pix_th=0.02"}
	if wantSound {
		filters = append(filters, "-af", "volumedetect")
	}
	out, err := exec.CommandContext(ctx, mediaCommand("ffmpeg"), append(filters, "-f", "null", "-")...).CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ErrCanceled
		}
		return nil, errors.New("成片读不完整，文件可能坏了")
	}
	black := 0.0
	for _, m := range blackSpan.FindAllStringSubmatch(string(out), -1) {
		a, _ := strconv.ParseFloat(m[1], 64)
		b, _ := strconv.ParseFloat(m[2], 64)
		black += b - a
	}
	if black > 0 {
		add("黑屏", fmt.Sprintf("有 %.1f 秒", black), false)
	} else {
		add("黑屏", "没有", true)
	}
	if wantSound {
		m := meanVolume.FindStringSubmatch(string(out))
		switch {
		case m == nil:
			add("声音", "没有声音", false)
		default:
			v, perr := strconv.ParseFloat(m[1], 64)
			loud := perr == nil && v > -40
			text := "正常"
			if !loud {
				text = "几乎听不见"
			}
			add("声音", text, loud)
		}
	}
	return checks, nil
}

// reportFilmCheck 自检并记进制作过程。发现问题不丢成片：片子留着，把问题说清楚。
func (e *Engine) reportFilmCheck(ctx context.Context, asset *Asset, ratio string, wantSound bool, report func(Step)) {
	step := Step{ID: "quality", Label: "成片自检", Status: "running", Origin: "code", Engine: "本机检查"}
	report(step)
	layout := ProductLayouts[ratio]
	var want float64
	if v, ok := asset.GetExtra("duration"); ok {
		want = floatOr(v, 0)
	}
	checks, err := inspectFilm(ctx, e.store.Path(asset), layout.Width, layout.Height, want, wantSound)
	bad, all := []string{}, []string{}
	for _, q := range checks {
		all = append(all, q.Label+"："+q.Value)
		if !q.Passed {
			bad = append(bad, q.Label+"："+q.Value)
		}
	}
	step.Status, step.Detail = "done", strings.Join(all, "；")
	if err != nil {
		step.Status, step.Error = "failed", Redact(err.Error())
	} else if len(bad) > 0 {
		step.Status, step.Error = "failed", strings.Join(bad, "；")
	}
	report(step)
}
