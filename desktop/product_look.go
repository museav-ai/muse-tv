package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"
)

// productLook 一种做法的版式：用哪个模板、多大画布、什么配色。
type productLook struct {
	kind        string
	ratio       string
	layout      ProductLayout
	vars        map[string]any
	placeholder func(ctx context.Context, file string) error
}

// talkTemplates 口播能用的版式。项目推荐版式写死了仓库信息，不开放给口播。
var talkTemplates = map[string]bool{"knowledge-paper": true, "knowledge-dark": true, "knowledge-gufeng": true}

func resolveProductLook(input ProductInput, ratio string, layout ProductLayout) (productLook, error) {
	switch input.Look {
	case "":
		return productLook{kind: "product", ratio: ratio, layout: layout, placeholder: func(ctx context.Context, file string) error {
			return placeholderImage(ctx, file, layout)
		}}, nil
	case "talk":
		style := GetStyle(firstNonEmpty(input.Style, "paper"))
		if style == nil {
			return productLook{}, fmt.Errorf("没有这个风格：%s", input.Style)
		}
		template := style.Template
		if !talkTemplates[template] {
			template = "knowledge-paper"
		}
		// 知识类版式只有竖版。
		l := ProductLayout{Template: template, Width: 1080, Height: 1920}
		return productLook{kind: "talk", ratio: "9:16", layout: l,
			vars: map[string]any{"bg": style.Bg, "accent1": style.Accent1, "accent2": style.Accent2, "source": escHTML(input.Source)},
			placeholder: func(ctx context.Context, file string) error {
				return runFfmpeg(ctx, []string{"-v", "error", "-y", "-f", "lavfi",
					"-i", fmt.Sprintf("gradients=size=%dx%d:c0=%s:c1=%s:nb_colors=2", l.Width, l.Height, strings.Replace(style.Bg, "#", "0x", 1), strings.Replace(style.Accent1, "#", "0x", 1)),
					"-frames:v", "1", file})
			}}, nil
	case "recommendation":
		if _, err := githubRepo(input.RepoURL); err != nil {
			return productLook{}, err
		}
		if len(input.AssetIDs) == 0 {
			return productLook{}, errors.New("请先选至少一张项目画面")
		}
		layout.Template = "project-recommendation"
		return productLook{kind: "recommendation", ratio: ratio, layout: layout,
			vars: map[string]any{"subtitle": escHTML(input.RepoURL), "fit": "contain"}}, nil
	}
	return productLook{}, fmt.Errorf("不支持的做法：%s", input.Look)
}

var repoPart = regexp.MustCompile(`^[\w.-]+$`)

// githubRepo 从地址里取「用户名/仓库名」，只认 github.com 的仓库主页。
func githubRepo(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	bad := errors.New("请输入 https://github.com/用户名/仓库名 这样的地址")
	if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil {
		return "", bad
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 {
		return "", bad
	}
	parts[1] = strings.TrimSuffix(parts[1], ".git")
	for _, p := range parts {
		if !repoPart.MatchString(p) || p == "." || p == ".." {
			return "", bad
		}
	}
	return parts[0] + "/" + parts[1], nil
}

// ProjectDraft 从公开仓库读出来的推荐草稿。
type ProjectDraft struct {
	Title    string   `json:"title"`
	RepoURL  string   `json:"repoUrl"`
	Lines    []string `json:"lines"`
	AssetIDs []string `json:"assetIds"`
}

// githubAPI 测试里换成本机地址。
var githubAPI = "https://api.github.com"

const draftImageMax = 2 << 20

// ghToken 只在访问真正的 api.github.com 时取，不会把登录态发到别处。
func ghToken(ctx context.Context) string {
	if githubAPI != "https://api.github.com" {
		return ""
	}
	for _, bin := range []string{"gh", "/opt/homebrew/bin/gh", "/usr/local/bin/gh"} {
		if path, err := exec.LookPath(bin); err == nil {
			if out, err := exec.CommandContext(ctx, path, "auth", "token", "--hostname", "github.com").Output(); err == nil {
				return strings.TrimSpace(string(out))
			}
		}
	}
	return ""
}

func githubGet(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubAPI+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "muse-tv")
	resp, err := http.DefaultClient.Do(req)
	// 不登录每小时只能查 60 次。撞上限时，本机登录过 gh 就借它的登录态再试一次。
	if err == nil && (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests) {
		if token := ghToken(ctx); token != "" {
			resp.Body.Close()
			req.Header.Set("Authorization", "Bearer "+token)
			resp, err = http.DefaultClient.Do(req)
		}
	}
	if err != nil {
		return fmt.Errorf("连不上 GitHub：%w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return errors.New("找不到这个项目，或它不是公开的")
	case http.StatusForbidden, http.StatusTooManyRequests:
		return errors.New("GitHub 限制了访问次数，请过一会儿再试")
	default:
		return fmt.Errorf("GitHub 返回 HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(out)
}

var (
	mdBullet = regexp.MustCompile(`^\s*[-*+]\s+\*\*`)
	mdLead   = regexp.MustCompile(`^\s*[-*+]\s+`)
	mdTag    = regexp.MustCompile(`<[^>]*>`)
	mdImage  = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	mdLink   = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	mdMark   = regexp.MustCompile("[*`#]")
	imgPath  = regexp.MustCompile(`(?i)(showcase|screenshots?|preview|images|docs/|webui|demo).*\.(png|jpe?g|webp)$`)
)

// draftSentence 去掉 Markdown 标记，取第一句，最长 80 字。
func draftSentence(s string) string {
	s = mdLead.ReplaceAllString(s, "")
	s = mdTag.ReplaceAllString(s, "")
	s = mdImage.ReplaceAllString(s, "")
	s = mdLink.ReplaceAllString(s, "$1")
	s = strings.Join(strings.Fields(mdMark.ReplaceAllString(s, "")), " ")
	if i := strings.IndexAny(s, "。！？"); i > 0 {
		s = s[:i]
	}
	return truncate(s, 80)
}

// DraftProjectRecommendation 读公开仓库的简介、README 和截图，起草旁白。
// 只摘原文，不编造功能；截图存进当前项目。
func (e *Engine) DraftProjectRecommendation(projectID, repoURL string) (*ProjectDraft, error) {
	if e.store == nil {
		return nil, errNoStore
	}
	if _, err := e.store.Project(projectID); err != nil {
		return nil, err
	}
	repo, err := githubRepo(repoURL)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var info struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := githubGet(ctx, "/repos/"+repo, &info); err != nil {
		return nil, err
	}
	type blob struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	decode := func(b blob) []byte {
		if b.Encoding != "base64" {
			return nil
		}
		data, _ := base64.StdEncoding.DecodeString(strings.ReplaceAll(b.Content, "\n", ""))
		return data
	}
	first := draftSentence(info.Description)
	if first == "" {
		first = "这是开源项目 " + truncate(info.Name, 55)
	}
	draft := &ProjectDraft{Title: truncate(info.Name, 40), RepoURL: "https://github.com/" + repo, Lines: []string{first}, AssetIDs: []string{}}
	var readme blob
	if err := githubGet(ctx, "/repos/"+repo+"/readme", &readme); err == nil {
		for _, line := range strings.Split(string(decode(readme)), "\n") {
			if len(draft.Lines) >= 5 {
				break
			}
			if mdBullet.MatchString(line) {
				if s := draftSentence(line); len([]rune(s)) >= 8 {
					draft.Lines = append(draft.Lines, s)
				}
			}
		}
	}
	draft.Lines = append(draft.Lines, "想了解更多，请访问项目主页")

	var tree struct {
		Tree []struct {
			Path string `json:"path"`
			Type string `json:"type"`
			Size int    `json:"size"`
			SHA  string `json:"sha"`
		} `json:"tree"`
	}
	// 截图拿不到不算失败：用户还可以自己导入图片。
	if err := githubGet(ctx, "/repos/"+repo+"/git/trees/HEAD?recursive=1", &tree); err == nil {
		sort.SliceStable(tree.Tree, func(i, j int) bool { return tree.Tree[i].Size > tree.Tree[j].Size })
		for _, item := range tree.Tree {
			if len(draft.AssetIDs) >= 4 {
				break
			}
			if item.Type != "blob" || !imgPath.MatchString(item.Path) || item.Size < 1000 || item.Size > draftImageMax {
				continue
			}
			var img blob
			if err := githubGet(ctx, "/repos/"+repo+"/git/blobs/"+url.PathEscape(item.SHA), &img); err != nil {
				continue
			}
			data := decode(img)
			mime := http.DetectContentType(data)
			if !strings.HasPrefix(mime, "image/") {
				continue
			}
			asset, err := e.store.AddAsset(projectID, fileBaseName(item.Path), mime, data, map[string]any{
				"source": "GitHub " + repo, "origin": "import", "engine": "GitHub 抓取", "sourcePath": item.Path})
			if err != nil {
				continue
			}
			draft.AssetIDs = append(draft.AssetIDs, asset.ID)
		}
	}
	return draft, nil
}
