package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestGithubRepoOnlyAcceptsRepoHome(t *testing.T) {
	if got, err := githubRepo("https://github.com/a/b.git"); err != nil || got != "a/b" {
		t.Fatalf("%q %v", got, err)
	}
	for _, bad := range []string{"", "http://github.com/a/b", "https://github.com/a", "https://evil.com/a/b", "https://u:p@github.com/a/b", "https://github.com/a/..", "https://github.com/a/b/issues"} {
		if _, err := githubRepo(bad); err == nil {
			t.Errorf("%q 应当被拒绝", bad)
		}
	}
}

func TestDraftProjectRecommendation(t *testing.T) {
	e, p := productClipEngine(t)
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 2000)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b64 := func(b []byte) map[string]string {
			return map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString(b)}
		}
		var out any
		switch {
		case strings.HasSuffix(r.URL.Path, "/readme"):
			out = b64([]byte("# 标题\n- **本机运行**：素材留在[自己电脑](x)上。第二句\n- 普通条目不要"))
		case strings.Contains(r.URL.Path, "/git/trees/"):
			out = map[string]any{"tree": []map[string]any{{"path": "docs/images/a.png", "type": "blob", "size": 2008, "sha": "s1"}, {"path": "src/logo.png", "type": "blob", "size": 2008, "sha": "s2"}}}
		case strings.Contains(r.URL.Path, "/git/blobs/"):
			out = b64(png)
		case r.URL.Path == "/repos/a/b":
			out = map[string]string{"name": "b", "description": "本地视频工作台。更多"}
		default:
			w.WriteHeader(404)
			return
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()
	old := githubAPI
	githubAPI = srv.URL
	defer func() { githubAPI = old }()
	d, err := e.DraftProjectRecommendation(p.ID, "https://github.com/a/b")
	if err != nil {
		t.Fatal(err)
	}
	if want := "本地视频工作台|本机运行：素材留在自己电脑上|想了解更多，请访问项目主页"; strings.Join(d.Lines, "|") != want {
		t.Fatalf("旁白：%v", d.Lines)
	}
	if len(d.AssetIDs) != 1 {
		t.Fatalf("只该取截图目录里的一张图，实际 %d", len(d.AssetIDs))
	}
	if _, err := e.DraftProjectRecommendation(p.ID, "https://github.com/a/none"); err == nil {
		t.Fatal("不存在的项目应当报错")
	}
}

// 口播与项目推荐真渲染一遍。
func TestTalkAndRecommendationProduceVideo(t *testing.T) {
	if FindChrome() == "" {
		t.Skip("没有 Chrome")
	}
	e, p := productClipEngine(t)
	e.speechOverride = func(ctx context.Context, projectID, text, tone, backend, model, voiceID, profile string, speed float64) (*Asset, error) {
		return addMedia(t, e, projectID, "v.wav", "audio/wav", "-f", "lavfi", "-i", "sine=f=440:d=0.6"), nil
	}
	img := addMedia(t, e, p.ID, "s.png", "image/png", "-f", "lavfi", "-i", "color=c=green:s=800x500", "-frames:v", "1")
	still := map[string]any{"motion": "none"}
	for name, c := range map[string]struct {
		in       ProductInput
		w, h     int
		template string
	}{
		"talk": {ProductInput{Look: "talk", Style: "starfield", Title: "光有多快", Source: "《物理学》", Lines: []string{"光一秒绕地球七圈半"}}, 1080, 1920, "knowledge-dark"},
		"repo": {ProductInput{Look: "recommendation", RepoURL: "https://github.com/a/b", Title: "b", Ratio: "16:9", AssetIDs: []string{img.ID}, Lines: []string{"本地视频工作台"}}, 1920, 1080, "project-recommendation"},
	} {
		c.in.ProjectID, c.in.Settings = p.ID, still
		film, err := e.MakeProductVideo(context.Background(), c.in, nil, nil)
		if err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if tpl, _ := film.GetExtra("template"); tpl != c.template {
			t.Errorf("%s 版式 %v", name, tpl)
		}
		if w, h, _ := videoSize(context.Background(), e.store.Path(film)); w != c.w || h != c.h {
			t.Errorf("%s 尺寸 %dx%d", name, w, h)
		}
		if keep := os.Getenv("REEL_TEST_KEEP_DIR"); keep != "" {
			data, _ := os.ReadFile(e.store.Path(film))
			_ = os.WriteFile(keep+"/"+name+".mp4", data, 0o600)
		}
	}
	if _, err := e.MakeProductVideo(context.Background(), ProductInput{ProjectID: p.ID, Look: "talk", Style: "没有", Lines: []string{"x"}}, nil, nil); err == nil {
		t.Error("不存在的风格应当报错")
	}
}
