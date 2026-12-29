package main

import (
	"context"
	"strings"
	"testing"
)

func levels(items []CheckItem) string {
	s := ""
	for _, i := range items {
		s += i.Area + ":" + i.Level + ":" + i.Text + "\n"
	}
	return s
}

func TestCheckBeforeRunFindsProblems(t *testing.T) {
	e, p := productClipEngine(t)
	e.aiSecrets = &testSecrets{data: map[string]string{}}
	small := addMedia(t, e, p.ID, "s.png", "image/png", "-f", "lavfi", "-i", "color=c=green:s=300x200", "-frames:v", "1")
	check := func(in map[string]any) string {
		items, err := e.CheckBeforeRun(p.ID, in)
		if err != nil {
			t.Fatal(err)
		}
		return levels(items)
	}
	got := check(map[string]any{"kind": "talk", "voiceBackend": "没有", "autoImages": true,
		"lines": []any{"大家好，今天说一款全网第一的杯子", "很好用", "很好用"}})
	for _, want := range []string{"第一句用「大家好」", "全网第一", "第 3 句和第 2 句一样", "没有标题", "流程:block:要自动配图"} {
		if !strings.Contains(got, want) {
			t.Errorf("没查出 %q：\n%s", want, got)
		}
	}
	got = check(map[string]any{"kind": "product", "title": "x", "assetIds": []any{small.ID}, "lines": []any{"一句", strings.Repeat("长", 81)}})
	for _, want := range []string{"文案:block:第 2 句有 81 字", "300×200", "2 句只有 1 张图"} {
		if !strings.Contains(got, want) {
			t.Errorf("没查出 %q：\n%s", want, got)
		}
	}
	got = check(map[string]any{"kind": "product-shot", "action": "杯子转一圈，写着 ¥99"})
	for _, want := range []string{"素材:block", "视频模型写字常写错"} {
		if !strings.Contains(got, want) {
			t.Errorf("没查出 %q：\n%s", want, got)
		}
	}
	got = check(map[string]any{"kind": "talk", "title": "光有多快", "lines": []any{"光一秒能绕地球七圈半", "可它从太阳到你眼前，要走八分钟", "你看到的太阳，永远是八分钟前的"}})
	if strings.Contains(got, "文案:warn") || strings.Contains(got, "文案:block") {
		t.Errorf("正常文案不该报问题：\n%s", got)
	}
}

func TestInspectFilm(t *testing.T) {
	e, p := productClipEngine(t)
	failed := func(args ...string) string {
		a := addMedia(t, e, p.ID, "f.mp4", "video/mp4", append(args, "-pix_fmt", "yuv420p", "-shortest")...)
		checks, err := inspectFilm(context.Background(), e.store.Path(a), 108, 192, 2, true)
		if err != nil {
			t.Fatal(err)
		}
		s := ""
		for _, c := range checks {
			if !c.Passed {
				s += c.Label + " "
			}
		}
		return strings.TrimSpace(s)
	}
	tone := []string{"-f", "lavfi", "-i", "sine=f=440:d=2"}
	good := append([]string{"-f", "lavfi", "-i", "testsrc=s=108x192:d=2"}, tone...)
	if s := failed(good...); s != "" {
		t.Errorf("好片子被判有问题：%s", s)
	}
	if s := failed(append([]string{"-f", "lavfi", "-i", "color=c=black:s=108x192:d=2"}, tone...)...); s != "黑屏" {
		t.Errorf("黑屏：%q", s)
	}
	if s := failed("-f", "lavfi", "-i", "testsrc=s=108x192:d=2"); s != "声音" {
		t.Errorf("无声：%q", s)
	}
	if s := failed("-f", "lavfi", "-i", "testsrc=s=192x108:d=4", "-f", "lavfi", "-i", "sine=f=440:d=4"); s != "画面尺寸 时长" {
		t.Errorf("尺寸时长：%q", s)
	}
}
