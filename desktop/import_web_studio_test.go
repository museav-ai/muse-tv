package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

// 网页版的项目迁进来后，桌面版打开并保存，旧字段一个都不能少；原目录不能被改。
func TestImportWebStudioKeepsEverything(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("没有 python3")
	}
	src, dst := t.TempDir(), t.TempDir()
	store := openTestStore(t, dst)
	if _, err := store.AddProject("原有短剧", "series"); err != nil {
		t.Fatal(err)
	}
	ledger := `{"projects":[{"id":"p1","name":"旧项目","createdAt":"2026-11-07T00:00:00Z","recommendationSettings":{"ratio":"9:16"}}],
"assets":[{"id":"a1","projectId":"p1","name":"旁白","mime":"audio/wav","file":"a1.wav","createdAt":"2026-11-07T00:00:00Z","source":"VoxFlow","tone":"温和"}],
"jobs":[{"id":"j1","projectId":"p1","input":{"kind":"talk"},"status":"succeeded","createdAt":"x","updatedAt":"x","message":"","assetId":"a1","steps":[{"id":"s","label":"配音","status":"done","durationMs":12}]}],
"voices":[],"sopVersions":[{"id":"sop"}]}`
	if err := os.MkdirAll(filepath.Join(src, "media"), 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(src, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("studio.json", ledger)
	write("media/a1.wav", "voice")
	for i := 0; i < 2; i++ { // 跑两次：第二次不能产生重复
		if out, err := exec.Command(python, "scripts/import-web-studio.py", src, dst, "--apply").CombinedOutput(); err != nil {
			t.Fatalf("%v：%s", err, out)
		}
	}
	reopened := openTestStore(t, dst) // 打开时会保存一次
	if got := len(reopened.State().Projects); got != 2 {
		t.Fatalf("应有 2 个项目，实际 %d", got)
	}
	read := func(path string) map[string][]map[string]any {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string][]map[string]any{}
		if err := json.Unmarshal(data, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	want, got := read(filepath.Join(src, "studio.json")), read(filepath.Join(dst, "studio.json"))
	for _, key := range []string{"projects", "assets", "jobs"} {
		last := got[key][len(got[key])-1]
		for field, value := range want[key][0] {
			if !reflect.DeepEqual(last[field], value) {
				t.Errorf("%s.%s 丢了或变了：%v → %v", key, field, value, last[field])
			}
		}
	}
	if data, _ := os.ReadFile(filepath.Join(src, "studio.json")); string(data) != ledger {
		t.Fatal("网页版原账本被改了")
	}
}
