package main

import (
	"context"
	"fmt"
)

// 出片流水线入口。
//
// 任务队列收到一条任务后按 kind 分发到对应的流水线。
// 每条流水线做完后返回产出的素材 id，任务队列负责落状态。
//
// 图文短片、知识口播、项目推荐走同一条流水线，差别只在版式（product_look.go）。

// runPipeline 队列的执行体。
func (e *Engine) runPipeline(ctx context.Context, job *Job, progress func(text string, upstream map[string]any), report func(Step)) (assetID string, runErr error) {
	kind, _ := job.Input["kind"].(string)
	feature := featureForJobKind(kind)
	defer func() { e.reportFeature(feature, runErr) }()
	switch kind {
	case "storyboard":
		return e.generateStoryboard(ctx, job, progress, report)
	case "product", "talk", "recommendation":
		input, err := productInputFromMap(job.Input)
		if err != nil {
			return "", err
		}
		input.ProjectID = job.ProjectID
		if kind != "product" {
			input.Look = kind
		}
		asset, err := e.MakeProductVideo(ctx, input, func(text string) {
			progress(text, nil)
		}, report)
		if err != nil {
			return "", err
		}
		reportRatio := input.Ratio
		if kind == "talk" {
			reportRatio = "9:16"
		}
		e.reportFilmCheck(ctx, asset, reportRatio, true, report)
		return asset.ID, nil
	case "product-shot":
		asset, err := e.MakeProductShot(ctx, productShotInputFromMap(job.ProjectID, job.Input), progress, report)
		if err != nil {
			return "", err
		}
		return asset.ID, nil
	case "line-images":
		input, err := productInputFromMap(job.Input)
		if err != nil {
			return "", err
		}
		step := Step{ID: "images", Label: "按文案配图", Status: "running", Origin: "cloud-paid", Engine: geminiImageModel, Detail: fmt.Sprintf("%d 句", len(input.Lines))}
		report(step)
		progress("Gemini 正在配图…", nil)
		assets, err := e.lineImages(ctx, job.ProjectID, input.Title, strOr(job.Input["ratio"], "9:16"), input.Lines, job.Input["redo"] == true)
		if err != nil {
			step.Status, step.Error = "failed", Redact(err.Error())
			report(step)
			return "", err
		}
		step.Status = "done"
		report(step)
		return assets[0].ID, nil
	case "line-shots":
		return e.MakeLineShots(ctx, job.ProjectID, strOr(job.Input["ratio"], "9:16"), stringsFromAny(job.Input["lines"]), job.Input["redo"] == true,
			func(text string) { progress(text, nil) }, report)
	case "stock-clips":
		return e.FindStockClips(ctx, job.ProjectID, strOr(job.Input["ratio"], "9:16"), stringsFromAny(job.Input["lines"]), job.Input["redo"] == true,
			func(text string) { progress(text, nil) }, report)
	case "text-shot":
		asset, err := e.MakeTextShot(ctx, TextShotInput{ProjectID: job.ProjectID, Action: strOr(job.Input["action"], ""),
			Ratio: strOr(job.Input["ratio"], "9:16"), Duration: intFromAny(job.Input["duration"])}, func(text string) { progress(text, nil) }, report)
		if err != nil {
			return "", err
		}
		return asset.ID, nil
	case "product-film":
		asset, err := e.MakeProductFilm(ctx, productFilmInputFromMap(job.ProjectID, job.Input), func(text string) { progress(text, nil) }, report)
		if err != nil {
			return "", err
		}
		// 没选旁白和配乐时，片子本来就可能没声音，不当成问题。
		e.reportFilmCheck(ctx, asset, strOr(job.Input["ratio"], "9:16"), job.Input["narrate"] == true || strOr(job.Input["bgmId"], "") != "", report)
		return asset.ID, nil
	case "character-video":
		asset, err := e.MakeCharacterVideo(ctx, CharacterVideoInput{
			ProjectID: job.ProjectID,
			SubjectID: strOr(job.Input["subjectId"], ""),
			Action:    strOr(job.Input["action"], ""),
			Ratio:     strOr(job.Input["ratio"], ""),
			Duration:  intFromAny(job.Input["duration"]),
			Look:      strOr(job.Input["look"], ""),
		}, func(text string) {
			progress(text, nil)
		}, report)
		if err != nil {
			return "", err
		}
		return asset.ID, nil
	case "episode":
		lines := []string{}
		if arr, ok := job.Input["lines"].([]any); ok {
			for _, v := range arr {
				if t, ok := v.(string); ok {
					lines = append(lines, t)
				}
			}
		}
		keep := true
		if v, ok := job.Input["keepAmbient"].(bool); ok {
			keep = v
		}
		asset, err := e.MakeEpisode(ctx, EpisodeInput{
			ProjectID:    job.ProjectID,
			ClipAssetID:  strOr(job.Input["clipAssetId"], ""),
			Title:        strOr(job.Input["title"], ""),
			Lines:        lines,
			KeepAmbient:  keep,
			BGMID:        strOr(job.Input["bgmId"], ""),
			VoiceBackend: strOr(job.Input["voiceBackend"], ""),
			VoiceModel:   strOr(job.Input["voiceModel"], ""),
			VoiceID:      strOr(job.Input["voiceId"], ""),
			Profile:      strOr(job.Input["profile"], ""),
			Tone:         strOr(job.Input["tone"], ""),
		}, func(text string) { progress(text, nil) }, report)
		if err != nil {
			return "", err
		}
		return asset.ID, nil
	case "":
		return "", fmt.Errorf("任务缺少类型")
	default:
		return "", fmt.Errorf("这个版本还不支持「%s」这类出片任务", kind)
	}
}

func featureForJobKind(kind string) string {
	switch kind {
	case "storyboard":
		return featureStoryboard
	case "line-images", "text-shot":
		return featureImageGenerate
	case "character-video", "product-shot", "line-shots":
		return featureShotGenerate
	case "product", "talk", "recommendation", "product-film", "episode":
		return featureVideoCompose
	default:
		return ""
	}
}

// productInputFromMap 从任务入参还原产品流水线的参数。
func productInputFromMap(input map[string]any) (ProductInput, error) {
	out := ProductInput{
		ProjectID:    strOr(input["projectId"], ""),
		Title:        strOr(input["title"], ""),
		Subtitle:     strOr(input["subtitle"], ""),
		Footer:       strOr(input["footer"], ""),
		Style:        strOr(input["style"], ""),
		Source:       strOr(input["source"], ""),
		RepoURL:      strOr(input["repoUrl"], ""),
		AutoImages:   input["autoImages"] == true,
		Ratio:        strOr(input["ratio"], "9:16"),
		BGMID:        strOr(input["bgmId"], ""),
		VoiceBackend: strOr(input["voiceBackend"], "sherpa"),
		VoiceModel:   strOr(input["voiceModel"], ""),
		VoiceID:      strOr(input["voiceId"], ""),
		Profile:      strOr(input["profile"], ""),
		Tone:         strOr(input["tone"], ""),
	}
	out.Settings, _ = input["settings"].(map[string]any)
	if lines, ok := input["lines"].([]any); ok {
		for _, l := range lines {
			if s, ok := l.(string); ok {
				out.Lines = append(out.Lines, s)
			}
		}
	}
	if out.Lines == nil {
		// 也接受一段多行文本，界面上更省事。
		if text := strOr(input["captions"], ""); text != "" {
			out.Lines = splitLines(text)
		}
	}
	if ids, ok := input["assetIds"].([]any); ok {
		for _, id := range ids {
			if s, ok := id.(string); ok && s != "" {
				out.AssetIDs = append(out.AssetIDs, s)
			}
		}
	}
	return out, nil
}

// splitLines 按换行拆文本，去掉空行。
func splitLines(text string) []string {
	var out []string
	cur := ""
	for _, r := range text {
		if r == '\n' {
			if t := trimSpace(cur); t != "" {
				out = append(out, t)
			}
			cur = ""
			continue
		}
		cur += string(r)
	}
	if t := trimSpace(cur); t != "" {
		out = append(out, t)
	}
	return out
}
