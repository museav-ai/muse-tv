package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// 商品视频：商品图 → H3 出真实感镜头 → 拼接、加字幕/旁白/片尾 → 成片。
//
// 拆成两条任务，因为两步的代价不同：
//
//	product-shot  联网计费。一次只出一个镜头，出来先看商品有没有走样，再决定用不用。
//	product-film  纯本机。字幕、价格、旁白、片尾都在这一步，改文案不用重新花钱出镜头。
//
// 价格和活动文案只由本机排版，不交给视频模型写 —— 模型写字会写错。

const (
	productShotMaxImages = 9 // H3 参考图上限
	productShotMaxAction = 2000
	productShotMaxBytes  = 8 << 20 // 中台单图上传上限
	productFilmMaxClips  = 8
	productFilmLineMax   = 40
	productEndCardSecs   = 2.0
	lineClipHoldMax      = 3.0 // 画面比旁白短时，最多定格几秒
)

// ProductShotInput 出一个商品镜头。
type ProductShotInput struct {
	ProjectID string
	AssetIDs  []string
	Action    string
	Ratio     string
	Duration  int
	// ResumeJobID 非空时不提交新任务，只把那条任务已经生成的镜头取回来。
	ResumeJobID string
}

// productShotPrompt 固定商品 → 动作 → 收尾。约束放在动作前后，动作本身照用户写的给。
func productShotPrompt(action string, spec shotSpec, images int) string {
	refs := "图1是商品参考图"
	if images > 1 {
		refs = fmt.Sprintf("图1到图%d是同一款商品的参考图（不同角度、状态或配件）", images)
	}
	return strings.Join([]string{
		fmt.Sprintf("【规格】%d 秒，%s，写实商业广告质感，光线自然。", spec.Duration, spec.Ratio),
		"【参考图分工】" + refs + "，只用于锁定商品外观；画面里不得出现拼图或参考图的原始白底。",
		"【商品】颜色、外形、比例、材质、配件与品牌标识全程和参考图一致；不得新增参考图里没有的结构、配件、功能或标识。",
		"【动作】" + strings.TrimSpace(action),
		"【收尾】最后一秒商品完整、清晰、稳定地停在画面里。",
		"【禁止】不生成字幕、价格、促销文字、水印。",
	}, "\n")
}

// productShotImages 校验并取出参考图的本机路径。付费之前把能拦的都拦下来。
func (e *Engine) productShotImages(projectID string, ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, errors.New("请先选至少一张商品图")
	}
	if len(ids) > productShotMaxImages {
		return nil, fmt.Errorf("商品图最多选 %d 张", productShotMaxImages)
	}
	files := make([]string, 0, len(ids))
	for _, id := range ids {
		asset, err := e.store.Asset(id, projectID)
		if err != nil {
			return nil, err
		}
		switch asset.MIME {
		case "image/png", "image/jpeg", "image/webp":
		default:
			return nil, fmt.Errorf("「%s」不能当商品图，请用 PNG、JPG 或 WebP", asset.Name)
		}
		file := e.store.Path(asset)
		info, err := os.Stat(file)
		if err != nil {
			return nil, fmt.Errorf("读不到商品图「%s」", asset.Name)
		}
		if info.Size() > productShotMaxBytes {
			return nil, fmt.Errorf("商品图「%s」超过 8 MB，请压缩后再试", asset.Name)
		}
		files = append(files, file)
	}
	return files, nil
}

// MakeProductShot 出一个商品镜头（联网计费，不自动重试提交）。
func (e *Engine) MakeProductShot(ctx context.Context, input ProductShotInput, progress func(string, map[string]any), report func(Step)) (*Asset, error) {
	if e.store == nil {
		return nil, errNoStore
	}
	if progress == nil {
		progress = func(string, map[string]any) {}
	}
	if report == nil {
		report = func(Step) {}
	}
	if input.ResumeJobID != "" {
		return e.resumeProductShot(ctx, input, progress, report)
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
	if input.Duration < h3Profile.MinDuration || input.Duration > h3Profile.MaxDuration {
		return nil, fmt.Errorf("镜头时长须在 %d 到 %d 秒之间", h3Profile.MinDuration, h3Profile.MaxDuration)
	}
	files, err := e.productShotImages(input.ProjectID, input.AssetIDs)
	if err != nil {
		return nil, err
	}
	project, err := e.store.Project(input.ProjectID)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, characterVideoTimeout)
	defer cancel()
	spec := shotSpec{Ratio: input.Ratio, Duration: input.Duration}
	prompt := productShotPrompt(action, spec, len(files))

	step := Step{ID: "video", Label: "生成商品镜头", Status: "running", Origin: "cloud-paid", Engine: h3Profile.Model,
		Detail: fmt.Sprintf("%d 秒 · %s · %d 张商品图", spec.Duration, spec.Ratio, len(files))}
	report(step)
	progress("正在生成商品镜头，通常要几分钟（占用 H3 额度）", map[string]any{"requestedModel": h3Profile.Model})

	var url string
	if e.productShotOverride != nil {
		url, err = e.productShotOverride(ctx, prompt, spec, files)
	} else {
		client := &MuseavClient{Workspace: strings.TrimSpace(project.WorkspaceID)}
		if err = client.Available(ctx); err == nil {
			url, err = client.GenerateVideo(ctx, h3Profile.Model, prompt, spec.Ratio, spec.Duration, files)
			if err != nil {
				err = fmt.Errorf("镜头没有生成完；请先到 MUSE AV 核对任务，确认没有扣额度再重试：%w", err)
			}
		}
	}
	if err != nil {
		step.Status, step.Error = "failed", Redact(err.Error())
		report(step)
		return nil, err
	}
	step.Status = "done"
	report(step)
	// 地址先落盘再下载：下载失败时凭它取回，不用再付一次钱。
	progress("镜头已生成，正在下载…", map[string]any{"url": url})
	return e.saveProductShot(ctx, input.ProjectID, url, action, prompt, spec, input.AssetIDs, report)
}

func (e *Engine) resumeProductShot(ctx context.Context, input ProductShotInput, progress func(string, map[string]any), report func(Step)) (*Asset, error) {
	old := e.GetJob(input.ResumeJobID)
	if old == nil || old.ProjectID != input.ProjectID || strOr(old.Input["kind"], "") != "product-shot" {
		return nil, errors.New("找不到要取回的镜头任务")
	}
	url := strOr(old.Upstream["url"], "")
	if url == "" {
		return nil, errors.New("这条任务没有留下镜头地址，请到 MUSE AV 任务列表里核对")
	}
	progress("正在取回已生成的镜头，不会重新扣额度…", map[string]any{"url": url})
	action := strOr(old.Input["action"], "")
	spec := shotSpec{Ratio: strOr(old.Input["ratio"], "9:16"), Duration: intFromAny(old.Input["duration"])}
	ids := stringsFromAny(old.Input["assetIds"])
	return e.saveProductShot(ctx, input.ProjectID, url, action, productShotPrompt(action, spec, len(ids)), spec, ids, report)
}

// saveProductShot 下载并入库。下载可以重试，它不花钱。
func (e *Engine) saveProductShot(ctx context.Context, projectID, url, action, prompt string, spec shotSpec, refs []string, report func(Step)) (*Asset, error) {
	step := Step{ID: "download", Label: "下载镜头", Status: "running", Origin: "code", Engine: "下载到本机"}
	report(step)
	client := &MuseavClient{}
	var data []byte
	var mime string
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ErrCanceled
			case <-time.After(time.Duration(attempt) * time.Second):
			}
		}
		if data, mime, err = client.DownloadVideo(ctx, url); err == nil {
			break
		}
	}
	if err != nil {
		err = fmt.Errorf("镜头已经生成，但下载失败；请点「取回镜头」，不要重新生成：%w", err)
		step.Status, step.Error = "failed", Redact(err.Error())
		report(step)
		return nil, err
	}
	asset, err := e.store.AddAsset(projectID, "商品镜头-"+truncate(action, 18)+".mp4", mimeOrVideo(mime), data, map[string]any{
		"source": "museav", "origin": "cloud", "engine": "museav · " + h3Profile.Model, "model": h3Profile.Model,
		"duration": spec.Duration, "ratio": spec.Ratio, "prompt": prompt, "script": action,
		"sourceUrl": url, "referenceIds": refs,
	})
	if err != nil {
		step.Status, step.Error = "failed", Redact(err.Error())
		report(step)
		return nil, err
	}
	step.Status, step.AssetID = "done", asset.ID
	report(step)
	return asset, nil
}

// ProductFilmInput 把镜头做成成片。
type ProductFilmInput struct {
	ProjectID string
	ClipIDs   []string
	// Lines 与 ClipIDs 一一对应，空串表示这个镜头没有文案。
	Lines       []string
	Title       string
	Ratio       string
	Captions    bool
	Narrate     bool
	KeepAmbient bool
	// BGMID 选了配乐就用配乐，不再保留镜头自带的声音（两种底叠起来会糊）。
	BGMID string

	EndCard    bool
	EndImageID string
	EndTitle   string
	EndOffer   string
	EndFooter  string

	VoiceBackend string
	VoiceModel   string
	VoiceID      string
	Profile      string
	Tone         string
}

// 字幕层：透明底，只有下方一句字幕。独立成常量而不是放进 templates/ ——
// 它不是能单独选用的版式，不该出现在版式清单里。
const productCaptionTemplate = `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><style>
*{box-sizing:border-box}html{background:transparent}
body{width:{{width}}px;height:{{height}}px;margin:0;background:transparent;color:#fff;font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Microsoft YaHei",sans-serif;position:relative;overflow:hidden}
.caption{position:absolute;left:8%;right:8%;bottom:{{bottom}}%;text-align:center}
.caption p{margin:0;font-size:{{captionSize}}px;line-height:1.32;font-weight:700;word-break:break-word;text-shadow:0 0 6px rgba(0,0,0,.95),0 3px 20px rgba(0,0,0,.8)}
</style></head><body><div class="caption"><p>{{caption}}</p></div></body></html>`

const productEndCardTemplate = `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><style>
*{box-sizing:border-box}
body{width:{{width}}px;height:{{height}}px;margin:0;background:#f4f3f0;color:#17191c;font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Microsoft YaHei",sans-serif;display:flex;flex-direction:{{direction}};align-items:center;justify-content:center;gap:{{gap}}px;padding:{{pad}}px;overflow:hidden}
.pic{flex:0 1 auto;max-width:{{picw}}px;max-height:{{pich}}px;object-fit:contain;border-radius:24px}
.pic[src=""]{display:none}
.text{max-width:{{textw}}px;text-align:{{align}}}
h1{margin:0;font-size:76px;line-height:1.2;font-weight:700;word-break:break-word}
.offer{margin:28px 0 0;font-size:60px;line-height:1.25;font-weight:700;color:#b8321f;word-break:break-word}
.foot{margin:32px 0 0;font-size:36px;line-height:1.4;color:#5c6168;word-break:break-word}
p:empty,h1:empty{display:none}
</style></head><body><img class="pic" src="{{image}}" alt=""><div class="text"><h1>{{endTitle}}</h1><p class="offer">{{endOffer}}</p><p class="foot">{{endFooter}}</p></div></body></html>`

// MakeProductFilm 拼接镜头，加字幕、旁白、片尾。纯本机，不计费。
func (e *Engine) MakeProductFilm(ctx context.Context, input ProductFilmInput, progress ProgressFunc, report func(Step)) (*Asset, error) {
	if e.store == nil {
		return nil, errNoStore
	}
	if progress == nil {
		progress = func(string) {}
	}
	if report == nil {
		report = func(Step) {}
	}
	layout, ok := ProductLayouts[input.Ratio]
	if !ok {
		return nil, errors.New("画幅只支持 9:16 或 16:9")
	}
	if len(input.ClipIDs) == 0 {
		return nil, errors.New("请先选要用的镜头")
	}
	if len(input.ClipIDs) > productFilmMaxClips {
		return nil, fmt.Errorf("一条成片最多用 %d 个镜头", productFilmMaxClips)
	}
	if len(input.Lines) > len(input.ClipIDs) {
		return nil, errors.New("文案比镜头多，请检查对应关系")
	}
	lines := make([]string, len(input.ClipIDs))
	hasLine := false
	for i, l := range input.Lines {
		lines[i] = strings.TrimSpace(l)
		if utf8.RuneCountInString(lines[i]) > productFilmLineMax {
			return nil, fmt.Errorf("第 %d 个镜头的文案超过 %d 字", i+1, productFilmLineMax)
		}
		hasLine = hasLine || lines[i] != ""
	}
	if (input.Captions || input.Narrate) && !hasLine {
		return nil, errors.New("开了字幕或旁白，但还没有写文案")
	}
	if input.EndCard && strings.TrimSpace(input.EndTitle+input.EndOffer+input.EndFooter) == "" && input.EndImageID == "" {
		return nil, errors.New("片尾还是空的，请填写内容或关掉片尾")
	}

	clips := make([]string, len(input.ClipIDs))
	durations := make([]float64, len(input.ClipIDs))
	stock := make([]bool, len(input.ClipIDs))
	for i, id := range input.ClipIDs {
		asset, err := e.store.Asset(id, input.ProjectID)
		if err != nil {
			return nil, err
		}
		if asset.MIME != "video/mp4" {
			return nil, fmt.Errorf("「%s」不是视频镜头", asset.Name)
		}
		clips[i] = e.store.Path(asset)
		if durations[i], err = videoStreamDuration(ctx, clips[i]); err != nil || durations[i] <= 0 {
			return nil, fmt.Errorf("读不出第 %d 个镜头的时长", i+1)
		}
		// 按句子备的画面往往比旁白长，整段放会拖沓：有旁白就跟着旁白走，没有就只留几秒。
		if stock[i] = extraString(asset, "clipLine") != ""; stock[i] && !(input.Narrate && lines[i] != "") {
			durations[i] = min(durations[i], stockIdleSecs)
		}
	}

	temp, err := os.MkdirTemp("", "reel-film-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(temp)

	run := func(def Step, fn func() error) error {
		def.Status = "running"
		report(def)
		progress("正在" + def.Label + "…")
		if err := fn(); err != nil {
			def.Status, def.Error = "failed", Redact(err.Error())
			if ctx.Err() != nil {
				err = ErrCanceled
				def.Status, def.Error = "canceled", ""
			}
			report(def)
			return err
		}
		def.Status = "done"
		report(def)
		return nil
	}

	// 旁白先做：念不完就在这里报错，不浪费后面的编码时间。
	voices := make([]VoiceClip, len(clips))
	if input.Narrate {
		backend := firstNonEmpty(input.VoiceBackend, e.defaultVoiceBackend())
		origin := VoiceChannelInfo(backend)
		for i, line := range lines {
			track := filepath.Join(temp, fmt.Sprintf("voice-%d.wav", i))
			voices[i] = VoiceClip{File: track}
			if line == "" {
				if err := silentWav(ctx, track, durations[i]); err != nil {
					return nil, err
				}
				continue
			}
			err := run(Step{ID: fmt.Sprintf("voice-%d", i), Label: fmt.Sprintf("配旁白 %d/%d", i+1, len(lines)),
				Origin: origin.Origin, Engine: origin.Engine, Detail: line}, func() error {
				asset, err := e.GenerateSpeech(ctx, input.ProjectID, line, input.Tone, backend, input.VoiceModel, input.VoiceID, input.Profile, 1)
				if err != nil {
					return err
				}
				file := e.store.Path(asset)
				d, err := ProbeDuration(ctx, file)
				if err != nil {
					return err
				}
				need := narrationLength([]float64{d}) + episodeTailMargin
				// 按句子备的画面短一点点，就停在最后一帧等念完，不让整条白做。
				if stock[i] && need > durations[i] && need-durations[i] <= lineClipHoldMax {
					durations[i] = need
				}
				if need > durations[i] {
					return fmt.Errorf("第 %d 个镜头的旁白要 %.1f 秒，镜头只有 %.1f 秒；请删短文案", i+1, need, durations[i])
				}
				if stock[i] {
					durations[i] = min(durations[i], need+stockTailExtra)
				}
				return buildNarration(ctx, []string{file}, []float64{d}, track)
			})
			if err != nil {
				return nil, err
			}
		}
	}

	overlays := make([]string, len(clips))
	if input.Captions {
		shots, at := []Shot{}, []int{}
		for i, line := range lines {
			if line != "" {
				shots = append(shots, Shot{Caption: escHTML(line), Vars: map[string]any{"captionSize": captionSize(line, layout)}})
				at = append(at, i)
			}
		}
		err := run(Step{ID: "captions", Label: "排字幕", Origin: "code", Engine: "本机 Chrome 渲染", Detail: fmt.Sprintf("%d 句", len(shots))}, func() error {
			bottom := 16
			if input.Ratio == "16:9" {
				bottom = 9
			}
			frames, err := e.renderInline(ctx, temp, "captions", productCaptionTemplate, shots, map[string]any{"bottom": bottom}, layout, true)
			if err != nil {
				return err
			}
			for n, f := range frames {
				overlays[at[n]] = f
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	frames := make([]string, len(clips))
	if err := run(Step{ID: "normalize", Label: "统一镜头尺寸", Origin: "code", Engine: "ffmpeg", Detail: fmt.Sprintf("%d 个镜头 · %d×%d", len(clips), layout.Width, layout.Height)}, func() error {
		for i, clip := range clips {
			frames[i] = filepath.Join(temp, fmt.Sprintf("clip-%d.mp4", i))
			if err := fitClip(ctx, clip, overlays[i], frames[i], durations[i], layout); err != nil {
				return fmt.Errorf("第 %d 个镜头处理失败：%w", i+1, err)
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	bed := ""
	if input.BGMID != "" {
		asset, err := e.store.Asset(input.BGMID, input.ProjectID)
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(asset.MIME, "audio/") {
			return nil, errors.New("配乐必须是音频")
		}
		bed = e.store.Path(asset)
	} else if input.KeepAmbient {
		if bed, err = ambientBed(ctx, clips, durations, input.EndCard, temp); err != nil {
			return nil, err
		}
	}

	if input.EndCard {
		if err := run(Step{ID: "endcard", Label: "做片尾", Origin: "code", Engine: "本机 Chrome 渲染", Detail: fmt.Sprintf("%.0f 秒", productEndCardSecs)}, func() error {
			shot := Shot{}
			if input.EndImageID != "" {
				asset, err := e.store.Asset(input.EndImageID, input.ProjectID)
				if err != nil {
					return err
				}
				if !strings.HasPrefix(asset.MIME, "image/") {
					return errors.New("片尾画面必须是图片")
				}
				shot.Image = e.store.Path(asset)
			}
			vars := map[string]any{"endTitle": escHTML(strings.TrimSpace(input.EndTitle)), "endOffer": escHTML(strings.TrimSpace(input.EndOffer)), "endFooter": escHTML(strings.TrimSpace(input.EndFooter)),
				"direction": "column", "gap": 80, "pad": 90, "picw": 820, "pich": 980, "textw": 900, "align": "center"}
			if input.Ratio == "16:9" {
				vars["direction"], vars["gap"], vars["pad"], vars["picw"], vars["pich"], vars["textw"], vars["align"] = "row", 110, 110, 760, 820, 800, "left"
			}
			out, err := e.renderInline(ctx, temp, "endcard", productEndCardTemplate, []Shot{shot}, vars, layout, false)
			if err != nil {
				return err
			}
			card := filepath.Join(temp, "endcard.mp4")
			// 和镜头走同一套编码参数，拼接时尺寸、像素比、帧率才一致。
			if err := runFfmpeg(ctx, []string{"-y", "-v", "error", "-loop", "1", "-framerate", "30", "-i", out[0], "-t", secs(productEndCardSecs),
				"-vf", "setsar=1,format=yuv420p", "-an", "-c:v", "libx264", "-preset", "veryfast", "-crf", "14", card}); err != nil {
				return err
			}
			frames = append(frames, card)
			durations = append(durations, productEndCardSecs)
			if input.Narrate {
				silent := filepath.Join(temp, "voice-end.wav")
				if err := silentWav(ctx, silent, productEndCardSecs); err != nil {
					return err
				}
				voices = append(voices, VoiceClip{File: silent})
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}
	if !input.Narrate {
		voices = nil
	}

	out := filepath.Join(temp, "film.mp4")
	gain := 1.0
	if input.Narrate {
		gain = episodeAmbientGain
	}
	var total float64
	if err := run(Step{ID: "compose", Label: "合成成片", Origin: "code", Engine: "ffmpeg 合成"}, func() error {
		var err error
		_, total, err = Compose(ctx, frames, durations, bed, voices, out, ComposeOpts{
			FPS: 30, BGMGain: gain, VoiceGain: DefaultVoiceGain, Duck: true, Normalize: true, Transition: "none",
		})
		return err
	}); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return nil, err
	}
	return e.store.AddAsset(input.ProjectID, firstNonEmpty(input.Title, input.EndTitle, "商品视频")+".mp4", "video/mp4", data, map[string]any{
		"source": "muse-tv", "origin": "code", "engine": "本地合成（商品镜头 + ffmpeg）",
		"width": layout.Width, "height": layout.Height, "duration": total, "hasAudio": input.Narrate || bed != "",
		"script": strings.Join(lines, "\n"), "ratio": input.Ratio, "clipIds": input.ClipIDs,
	})
}

func (e *Engine) renderInline(ctx context.Context, temp, name, tpl string, shots []Shot, vars map[string]any, layout ProductLayout, transparent bool) ([]string, error) {
	file := filepath.Join(temp, name+".html")
	if err := os.WriteFile(file, []byte(tpl), 0o600); err != nil {
		return nil, err
	}
	vars["width"], vars["height"] = layout.Width, layout.Height
	return RenderFrames(ctx, RenderOpts{Template: file, Shots: shots, Vars: vars, OutDir: filepath.Join(temp, name),
		Width: layout.Width, Height: layout.Height, Motion: "none", FPS: 30, Transparent: transparent})
}

// fitClip 把镜头铺进成片画幅并叠字幕。
//
// 比例接近（H3 的 768×1344 对 9:16）就裁掉一点边铺满；横竖不一致时不硬裁 ——
// 商品会被切掉 —— 改成完整显示，四周用同画面的虚化垫底。
func fitClip(ctx context.Context, clip, overlay, out string, duration float64, layout ProductLayout) error {
	w, h, err := videoSize(ctx, clip)
	if err != nil {
		return err
	}
	target := float64(layout.Width) / float64(layout.Height)
	ratio := float64(w) / float64(h) / target
	size := fmt.Sprintf("%d:%d", layout.Width, layout.Height)
	filter := fmt.Sprintf("[0:v]scale=%s:force_original_aspect_ratio=increase,crop=%s,setsar=1[base]", size, size)
	if ratio < 0.92 || ratio > 1.08 {
		filter = fmt.Sprintf("[0:v]split=2[a][b];[a]scale=%s:force_original_aspect_ratio=increase,crop=%s,boxblur=40:2[bg];"+
			"[b]scale=%s:force_original_aspect_ratio=decrease[fg];[bg][fg]overlay=(W-w)/2:(H-h)/2,setsar=1[base]", size, size, size)
	}
	args := []string{"-y", "-v", "error", "-i", clip}
	last := "[base]"
	if overlay != "" {
		args = append(args, "-i", overlay)
		filter += ";[base][1:v]overlay=0:0[capped]"
		last = "[capped]"
	}
	filter += ";" + last + fmt.Sprintf("fps=30,tpad=stop_mode=clone:stop_duration=%g,format=yuv420p[v]", lineClipHoldMax)
	args = append(args, "-filter_complex", filter, "-map", "[v]", "-an", "-t", secs(duration),
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "14", out)
	return runFfmpeg(ctx, args)
}

// ambientBed 把每个镜头自带的声音按镜头时长接成一整条；都没有声音时返回空。
func ambientBed(ctx context.Context, clips []string, durations []float64, endCard bool, temp string) (string, error) {
	args := []string{"-y", "-v", "error"}
	filters, parts := []string{}, ""
	any := false
	for i, clip := range clips {
		if hasAudioStream(ctx, clip) {
			any = true
			args = append(args, "-i", clip)
		} else {
			args = append(args, "-f", "lavfi", "-t", secs(durations[i]), "-i", "anullsrc=r=48000:cl=stereo")
		}
		filters = append(filters, fmt.Sprintf("[%d:a]aresample=48000,aformat=channel_layouts=stereo,apad=whole_dur=%s,atrim=0:%s,asetpts=PTS-STARTPTS[a%d]", i, secs(durations[i]), secs(durations[i]), i))
		parts += fmt.Sprintf("[a%d]", i)
	}
	if !any {
		return "", nil
	}
	n := len(clips)
	if endCard {
		args = append(args, "-f", "lavfi", "-t", secs(productEndCardSecs), "-i", "anullsrc=r=48000:cl=stereo")
		parts += fmt.Sprintf("[%d:a]", n)
		n++
	}
	out := filepath.Join(temp, "ambient.wav")
	filters = append(filters, fmt.Sprintf("%sconcat=n=%d:v=0:a=1[out]", parts, n))
	args = append(args, "-filter_complex", strings.Join(filters, ";"), "-map", "[out]", out)
	return out, runFfmpeg(ctx, args)
}

func silentWav(ctx context.Context, out string, duration float64) error {
	return runFfmpeg(ctx, []string{"-y", "-v", "error", "-f", "lavfi", "-t", secs(duration), "-i", "anullsrc=r=48000:cl=mono", out})
}

func secs(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }

// videoStreamDuration 取画面流的时长：音轨常比画面长一点，按整个文件算会在镜头尾巴上冻帧。
func videoStreamDuration(ctx context.Context, file string) (float64, error) {
	out, err := exec.CommandContext(ctx, mediaCommand("ffprobe"), "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=duration", "-of", "csv=p=0", file).Output()
	if err == nil {
		if d, perr := strconv.ParseFloat(strings.Trim(strings.TrimSpace(string(out)), ","), 64); perr == nil && d > 0 {
			return d, nil
		}
	}
	return ProbeDuration(ctx, file)
}

func videoSize(ctx context.Context, file string) (int, int, error) {
	out, err := exec.CommandContext(ctx, mediaCommand("ffprobe"), "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height", "-of", "csv=p=0:s=x", file).Output()
	if err != nil {
		return 0, 0, err
	}
	var w, h int
	if _, err := fmt.Sscanf(strings.TrimSpace(string(out)), "%dx%d", &w, &h); err != nil || w <= 0 || h <= 0 {
		return 0, 0, errors.New("读不出画面尺寸")
	}
	return w, h, nil
}

func stringsFromAny(v any) []string {
	out := []string{}
	if arr, ok := v.([]any); ok {
		for _, item := range arr {
			s, _ := item.(string)
			out = append(out, s)
		}
	}
	return out
}

func productShotInputFromMap(projectID string, in map[string]any) ProductShotInput {
	return ProductShotInput{ProjectID: projectID, AssetIDs: stringsFromAny(in["assetIds"]), Action: strOr(in["action"], ""),
		Ratio: strOr(in["ratio"], "9:16"), Duration: intFromAny(in["duration"]), ResumeJobID: strOr(in["resumeJobId"], "")}
}

func productFilmInputFromMap(projectID string, in map[string]any) ProductFilmInput {
	flag := func(key string) bool { v, _ := in[key].(bool); return v }
	return ProductFilmInput{ProjectID: projectID, ClipIDs: stringsFromAny(in["clipIds"]), Lines: stringsFromAny(in["lines"]),
		Title: strOr(in["title"], ""), Ratio: strOr(in["ratio"], "9:16"),
		Captions: flag("captions"), Narrate: flag("narrate"), KeepAmbient: flag("keepAmbient"), BGMID: strOr(in["bgmId"], ""),
		EndCard: flag("endCard"), EndImageID: strOr(in["endImageId"], ""), EndTitle: strOr(in["endTitle"], ""),
		EndOffer: strOr(in["endOffer"], ""), EndFooter: strOr(in["endFooter"], ""),
		VoiceBackend: strOr(in["voiceBackend"], ""), VoiceModel: strOr(in["voiceModel"], ""), VoiceID: strOr(in["voiceId"], ""),
		Profile: strOr(in["profile"], ""), Tone: strOr(in["tone"], "")}
}
