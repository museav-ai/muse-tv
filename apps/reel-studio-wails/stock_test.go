package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestStockClipsToFilm(t *testing.T) {
	if FindChrome() == "" {
		t.Skip("没有 Chrome")
	}
	e, p := productClipEngine(t)
	e.aiSecrets = &testSecrets{data: map[string]string{}}
	src, err := os.ReadFile(e.store.Path(addMedia(t, e, p.ID, "x.mp4", "video/mp4", "-f", "lavfi", "-i", "testsrc=s=720x1280:d=9", "-pix_fmt", "yuv420p")))
	if err != nil {
		t.Fatal(err)
	}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/f/") {
			if strings.HasSuffix(r.URL.Path, "/12") {
				w.WriteHeader(500) // 这一段下不来，应当自动换下一段
				return
			}
			_, _ = w.Write(append(append([]byte{}, src...), r.URL.Path...))
			return
		}
		if r.Header.Get("Authorization") != "good" {
			w.WriteHeader(401)
			return
		}
		if q := r.URL.Query(); q.Get("orientation") != "portrait" || q.Get("query") == "" {
			t.Errorf("搜索参数不对：%v", q)
		}
		vids := []map[string]any{}
		for _, v := range []struct{ id, secs, side int }{{10, 1, 1080}, {11, 9, 360}, {12, 9, 1080}, {13, 9, 1080}, {14, 9, 1080}, {15, 9, 1080}} {
			vids = append(vids, map[string]any{"id": v.id, "duration": v.secs, "url": "https://www.pexels.com/video/1", "user": map[string]any{"name": "Ann"},
				"video_files": []any{map[string]any{"file_type": "application/x-mpegURL", "width": nil, "height": nil, "link": "x"},
					map[string]any{"file_type": "video/mp4", "width": v.side, "height": v.side * 16 / 9, "link": fmt.Sprintf("%s/f/%d", srv.URL, v.id)}}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"videos": vids})
	}))
	defer srv.Close()
	oldAPI, oldHost := pexelsAPI, stockFileHost
	pexelsAPI, stockFileHost = srv.URL, func(u *url.URL) bool { return true }
	defer func() { pexelsAPI, stockFileHost = oldAPI, oldHost }()

	lines := []string{"闹钟响了三遍", "窗外还是黑的"}
	find := func(l []string, redo bool) (string, error) {
		return e.FindStockClips(context.Background(), p.ID, "9:16", l, redo, func(string) {}, func(Step) {})
	}
	if _, err := find(lines, false); err == nil || !strings.Contains(err.Error(), "Pexels API Key") {
		t.Fatalf("没有 Key：%v", err)
	}
	if err := e.SavePexelsKey("bad"); err == nil || e.HasPexelsKey() {
		t.Fatal("坏 Key 不该存")
	}
	if err := e.SavePexelsKey("good"); err != nil {
		t.Fatal(err)
	}
	if _, err := find(lines, false); err != nil {
		t.Fatal(err)
	}
	stockID := func(id string) string {
		a, err := e.store.Asset(id, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		return extraString(a, "stockId")
	}
	ids := e.LineClipsFor(p.ID, clipFromStock, "9:16", lines)
	if stockID(ids[0]) != "13" || stockID(ids[1]) != "14" {
		t.Fatalf("该跳过太短、太糊和下不来的，且不重复：%s %s", stockID(ids[0]), stockID(ids[1]))
	}
	swapped, err := find(lines[:1], true)
	if err != nil || stockID(swapped) != "15" {
		t.Fatalf("换一个应给没用过的：%v", err)
	}
	if _, err := find(lines[:1], true); err == nil {
		t.Fatal("没有可换的应当报错")
	}

	e.speechOverride = func(ctx context.Context, projectID, text, tone, backend, model, voiceID, profile string, speed float64) (*Asset, error) {
		return addMedia(t, e, projectID, "v.wav", "audio/wav", "-f", "lavfi", "-i", "sine=f=440:d=1.5"), nil
	}
	film, err := e.MakeProductFilm(context.Background(), ProductFilmInput{ProjectID: p.ID, ClipIDs: ids, Lines: lines, Ratio: "9:16", Captions: true, Narrate: true}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := ProbeDuration(context.Background(), e.store.Path(film))
	if err != nil || d < 3 || d > 8 {
		t.Fatalf("两段 9 秒实拍应跟着旁白剪短，实际 %.1f 秒 %v", d, err)
	}
}

func TestStockOnlyDownloadsFromPexels(t *testing.T) {
	for link, want := range map[string]bool{"https://videos.pexels.com/a.mp4": true, "http://videos.pexels.com/a.mp4": false, "https://evilpexels.com/a": false, "https://pexels.com.evil.com/a": false} {
		if u, _ := url.Parse(link); stockFileHost(u) != want {
			t.Errorf("%s 应为 %v", link, want)
		}
	}
}
