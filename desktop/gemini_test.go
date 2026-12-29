package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func fakeGemini(t *testing.T, e *Engine, reply func(body map[string]any) (int, any)) *atomic.Int32 {
	t.Helper()
	var paid atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.RawQuery, "key=") {
			t.Error("密钥不能放进地址")
		}
		if r.Header.Get("x-goog-api-key") != "good" {
			w.WriteHeader(400)
			_, _ = io.WriteString(w, `{"error":{"message":"API key not valid."}}`)
			return
		}
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `{}`)
			return
		}
		paid.Add(1)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		code, out := reply(body)
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(out)
	}))
	old := geminiAPI
	geminiAPI = srv.URL
	t.Cleanup(func() { geminiAPI = old; srv.Close() })
	e.aiSecrets = &testSecrets{data: map[string]string{}}
	return &paid
}

func geminiReply(kind, mime string, data []byte) any {
	return map[string]any{"steps": []any{map[string]any{"type": "thought"}, map[string]any{"type": "model_output",
		"content": []any{map[string]any{"type": kind, "mime_type": mime, "data": base64.StdEncoding.EncodeToString(data)}}}}}
}

func TestGeminiKeyIsCheckedBeforeSaving(t *testing.T) {
	e, _ := productClipEngine(t)
	fakeGemini(t, e, nil)
	if err := e.SaveGeminiKey("bad"); err == nil || e.HasGeminiKey() {
		t.Fatalf("坏 Key 不该存下来：%v", err)
	}
	if err := e.SaveGeminiKey(" good "); err != nil || !e.HasGeminiKey() {
		t.Fatalf("好 Key 应当存下来：%v", err)
	}
}

func TestLineImagesReuseAndKeepPartialResults(t *testing.T) {
	e, p := productClipEngine(t)
	broken := true
	paid := fakeGemini(t, e, func(body map[string]any) (int, any) {
		text, _ := json.Marshal(body["input"])
		if broken && strings.Contains(string(text), "第二句") {
			return 429, map[string]any{}
		}
		return 200, geminiReply("image", "image/png", append([]byte("\x89PNG\r\n\x1a\n"), text...))
	})
	if err := e.SaveGeminiKey("good"); err != nil {
		t.Fatal(err)
	}
	lines := []string{"第一句", "第二句"}
	if _, err := e.lineImages(context.Background(), p.ID, "题", "1:1", lines, false); err == nil || !strings.Contains(err.Error(), "第 2 句") {
		t.Fatalf("应说清是哪一句：%v", err)
	}
	broken = false
	got, err := e.lineImages(context.Background(), p.ID, "题", "1:1", lines, false)
	if err != nil || len(got) != 2 || got[0] == nil || got[1] == nil {
		t.Fatalf("%v %v", got, err)
	}
	if paid.Load() != 3 {
		t.Fatalf("已配好的第一句不该再付钱，共请求 %d 次", paid.Load())
	}
	if ids := e.LineImagesFor(p.ID, "1:1", []string{"第二句", "没配过"}); ids[0] != got[1].ID || ids[1] != "" {
		t.Fatalf("配图没有对上句子：%v", ids)
	}
	if _, err := e.lineImages(context.Background(), p.ID, "题", "1:1", lines[:1], true); err != nil || paid.Load() != 4 {
		t.Fatalf("换一张应当重新出图：%v，请求 %d 次", err, paid.Load())
	}
}

func TestTextShot(t *testing.T) {
	e, p := productClipEngine(t)
	clip := addMedia(t, e, p.ID, "x.mp4", "video/mp4", "-f", "lavfi", "-i", "color=c=blue:s=72x128:d=1", "-pix_fmt", "yuv420p")
	data, err := os.ReadFile(e.store.Path(clip))
	if err != nil {
		t.Fatal(err)
	}
	fail := false
	var paid0 atomic.Int32 // 每次内容不同，避免被去重
	paid := fakeGemini(t, e, func(body map[string]any) (int, any) {
		if fail {
			return 500, map[string]any{}
		}
		if f := body["response_format"].(map[string]any); (f["duration"] != "5s" && f["duration"] != "4s") || f["aspect_ratio"] != "9:16" || body["store"] != false {
			t.Errorf("请求不对：%v", body)
		}
		return 200, geminiReply("video", "video/mp4", append(append([]byte{}, data...), byte(paid0.Add(1))))
	})
	shoot := func(secs int) (*Asset, error) {
		return e.MakeTextShot(context.Background(), TextShotInput{ProjectID: p.ID, Action: "小巷", Ratio: "9:16", Duration: secs}, func(string) {}, func(Step) {})
	}
	if _, err := shoot(5); err == nil {
		t.Fatal("没有 Key 应当报错")
	}
	if err := e.SaveGeminiKey("good"); err != nil {
		t.Fatal(err)
	}
	if _, err := shoot(16); err == nil || paid.Load() != 0 {
		t.Fatal("超长应在付费前拦下")
	}
	if a, err := shoot(5); err != nil || a.MIME != "video/mp4" {
		t.Fatalf("%v %v", a, err)
	}
	paidBefore := paid.Load()
	quiet := func(string) {}
	for range 2 { // 第二次应当全部复用，不再付钱
		if _, err := e.MakeLineShots(context.Background(), p.ID, "9:16", []string{"十个字的一句旁白文案"}, false, quiet, func(Step) {}); err != nil {
			t.Fatal(err)
		}
	}
	if paid.Load() != paidBefore+1 {
		t.Fatalf("同一句话重复付钱：%d 次", paid.Load()-paidBefore)
	}
	fail = true
	before := paid.Load()
	if _, err := shoot(5); err == nil || paid.Load() != before+1 {
		t.Fatal("失败不能自动重试")
	}
}
