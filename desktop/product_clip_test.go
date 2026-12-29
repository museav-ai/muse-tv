package main

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func productClipEngine(t *testing.T) (*Engine, *Project) {
	t.Helper()
	store := openTestStore(t, t.TempDir())
	e := &Engine{store: store}
	e.queue = NewJobQueue(store, e.runPipeline)
	p, err := store.AddProject("商品", "clip")
	if err != nil {
		t.Fatal(err)
	}
	return e, p
}

func addMedia(t *testing.T, e *Engine, projectID, name, mime string, args ...string) *Asset {
	t.Helper()
	file := filepath.Join(t.TempDir(), name)
	if err := runFfmpeg(context.Background(), append(append([]string{"-y", "-v", "error"}, args...), file)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	a, err := e.store.AddAsset(projectID, name, mime, data, nil)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// 入参不对时必须在付费提交之前就拦下。
func TestProductShotRejectsBeforePaying(t *testing.T) {
	e, p := productClipEngine(t)
	calls := 0
	e.productShotOverride = func(context.Context, string, shotSpec, []string) (string, error) { calls++; return "", nil }
	img, err := e.store.AddAsset(p.ID, "水壶", "image/png", []byte("png"), nil)
	if err != nil {
		t.Fatal(err)
	}
	video, err := e.store.AddAsset(p.ID, "片子", "video/mp4", []byte("mp4"), nil)
	if err != nil {
		t.Fatal(err)
	}
	ok := ProductShotInput{ProjectID: p.ID, AssetIDs: []string{img.ID}, Action: "展示", Ratio: "9:16", Duration: 8}
	cases := map[string]func(*ProductShotInput){
		"没有图":  func(i *ProductShotInput) { i.AssetIDs = nil },
		"图太多":  func(i *ProductShotInput) { i.AssetIDs = make([]string, 10) },
		"不是图":  func(i *ProductShotInput) { i.AssetIDs = []string{video.ID} },
		"没写动作": func(i *ProductShotInput) { i.Action = " " },
		"太短":   func(i *ProductShotInput) { i.Duration = 3 },
		"太长":   func(i *ProductShotInput) { i.Duration = 16 },
		"画幅":   func(i *ProductShotInput) { i.Ratio = "1:1" },
	}
	for name, mutate := range cases {
		in := ok
		mutate(&in)
		if _, err := e.MakeProductShot(context.Background(), in, nil, nil); err == nil {
			t.Errorf("%s：应当报错", name)
		}
	}
	if calls != 0 {
		t.Fatalf("校验没过却提交了 %d 次付费生成", calls)
	}
}

// 下载失败后能取回，且不会再提交一次付费生成。
func TestProductShotResumeDoesNotPayAgain(t *testing.T) {
	e, p := productClipEngine(t)
	down := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Write([]byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom"))
	}))
	defer srv.Close()
	calls := 0
	var files []string
	e.productShotOverride = func(_ context.Context, prompt string, _ shotSpec, f []string) (string, error) {
		calls++
		files = f
		for _, want := range []string{"单手开盖", "图1到图2", "不生成字幕"} {
			if !strings.Contains(prompt, want) {
				t.Errorf("提示词缺 %q", want)
			}
		}
		return srv.URL + "/v.mp4", nil
	}
	ids := []any{}
	for _, n := range []string{"正面", "开盖"} {
		a, err := e.store.AddAsset(p.ID, n, "image/png", []byte(n), nil)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.ID)
	}
	run := func(input map[string]any) *Job {
		job, err := e.SubmitJob(p.ID, input)
		if err != nil {
			t.Fatal(err)
		}
		e.queue.pump(context.Background())
		return e.GetJob(job.ID)
	}
	first := run(map[string]any{"kind": "product-shot", "assetIds": ids, "action": "单手开盖", "ratio": "9:16", "duration": 8})
	if first.Status != "failed" || strOr(first.Upstream["url"], "") == "" {
		t.Fatalf("下载失败应保留镜头地址：%+v", first)
	}
	if len(files) != 2 {
		t.Fatalf("两张商品图都要送出去，实际 %d", len(files))
	}
	down = false
	second := run(map[string]any{"kind": "product-shot", "resumeJobId": first.ID})
	if second.Status != "succeeded" || second.AssetID == "" {
		t.Fatalf("取回失败：%s", second.Error)
	}
	if calls != 1 {
		t.Fatalf("取回时又提交了付费生成，共 %d 次", calls)
	}
}

func lumaAt(t *testing.T, file string, at float64, crop string) float64 {
	t.Helper()
	out, err := exec.Command(mediaCommand("ffmpeg"), "-v", "error", "-ss", secs(at), "-i", file, "-frames:v", "1",
		"-vf", "crop="+crop+",scale=1:1:flags=area,format=gray", "-f", "rawvideo", "-").Output()
	if err != nil || len(out) == 0 {
		t.Fatalf("取画面失败：%v", err)
	}
	return float64(out[0])
}

// 横竖镜头混用 + 字幕 + 旁白 + 图片片尾：真渲染、真合成。
func TestProductFilmEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("没有 ffmpeg")
	}
	if FindChrome() == "" {
		t.Skip("没有 Chrome")
	}
	e, p := productClipEngine(t)
	voiceSecs := 1.0
	e.speechOverride = func(ctx context.Context, projectID, text, tone, backend, model, voiceID, profile string, speed float64) (*Asset, error) {
		return addMedia(t, e, projectID, "v.wav", "audio/wav", "-f", "lavfi", "-i", fmt.Sprintf("sine=f=440:d=%.2f", voiceSecs)), nil
	}
	gray := func(size string, d int) string { return fmt.Sprintf("color=c=0x404040:s=%s:r=24:d=%d", size, d) }
	tall := addMedia(t, e, p.ID, "tall.mp4", "video/mp4", "-f", "lavfi", "-i", gray("768x1344", 3), "-f", "lavfi", "-i", "sine=f=200:d=3", "-pix_fmt", "yuv420p")
	wide := addMedia(t, e, p.ID, "wide.mp4", "video/mp4", "-f", "lavfi", "-i", gray("1344x768", 2), "-pix_fmt", "yuv420p")
	img := addMedia(t, e, p.ID, "end.png", "image/png", "-f", "lavfi", "-i", "color=c=green:s=600x800", "-frames:v", "1")
	in := ProductFilmInput{ProjectID: p.ID, ClipIDs: []string{tall.ID, wide.ID}, Lines: []string{"单手开盖 <随时> 喝水", ""}, Ratio: "9:16",
		Captions: true, Narrate: true, KeepAmbient: true, EndCard: true, EndImageID: img.ID, EndTitle: "运动水壶", EndOffer: "到手价 99 元"}
	film, err := e.MakeProductFilm(context.Background(), in, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	file := e.store.Path(film)
	if keep := os.Getenv("REEL_TEST_KEEP"); keep != "" {
		data, _ := os.ReadFile(file)
		_ = os.WriteFile(keep, data, 0o600)
	}
	d, err := videoStreamDuration(context.Background(), file)
	if err != nil || math.Abs(d-7) > 0.15 {
		t.Fatalf("时长应为 3+2+2 秒，实际 %.2f（%v）", d, err)
	}
	if w, h, _ := videoSize(context.Background(), file); w != 1080 || h != 1920 {
		t.Fatalf("尺寸 %dx%d", w, h)
	}
	if !hasAudioStream(context.Background(), file) {
		t.Fatal("成片没有声音")
	}
	// 字幕只在第一个镜头的下方；镜头其余部分不能被字幕层盖黑。
	const captionArea, topArea = "900:260:90:1380", "900:260:90:300"
	base := lumaAt(t, file, 1.5, topArea)
	if base < 45 || base > 80 {
		t.Fatalf("画面被字幕层盖住了，亮度 %.0f", base)
	}
	if got := lumaAt(t, file, 1.5, captionArea); math.Abs(got-base) < 2 {
		t.Fatalf("字幕没有出现在画面上：%.0f 对 %.0f", got, base)
	}
	if got := lumaAt(t, file, 6, "200:100:0:0"); got < 200 {
		t.Fatalf("片尾没有接上，亮度 %.0f", got)
	}

	voiceSecs = 2.5
	if _, err := e.MakeProductFilm(context.Background(), in, nil, nil); err == nil || !strings.Contains(err.Error(), "删短") {
		t.Fatalf("旁白念不完应当报错，实际 %v", err)
	}
	in.Lines = nil
	if _, err := e.MakeProductFilm(context.Background(), in, nil, nil); err == nil {
		t.Fatal("开了字幕却没有文案，应当报错而不是默默出片")
	}
}
