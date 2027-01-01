package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const testModeMarker = "muse-tv-test-mode"

func hasTestModeMarker(executable string) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	marker := filepath.Join(filepath.Dir(filepath.Dir(executable)), "Resources", testModeMarker)
	_, err := os.Stat(marker)
	return err == nil
}

func testModeEnabled(executable string, environ []string) bool {
	for _, item := range environ {
		if item == "REEL_STUDIO_TEST_MODE=1" {
			return true
		}
	}
	return hasTestModeMarker(executable)
}

func resolveStartupDataDir(executable string, environ []string) (bool, string, error) {
	var testMode, configured string
	for _, item := range environ {
		key, value, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		switch key {
		case "REEL_STUDIO_TEST_MODE":
			testMode = value
		case "REEL_STUDIO_DATA_DIR":
			configured = value
		}
	}
	if testMode != "" && testMode != "1" {
		return false, "", fmt.Errorf("REEL_STUDIO_TEST_MODE 只接受 1")
	}
	isTestMode := testMode == "1" || hasTestModeMarker(executable)
	if isTestMode && strings.TrimSpace(configured) == "" {
		return true, "", fmt.Errorf("测试模式必须设置 REEL_STUDIO_DATA_DIR 为隔离数据目录")
	}
	mode := ""
	if isTestMode {
		mode = "1"
	}
	root, err := startupStudioRoot(mode, configured)
	return isTestMode, root, err
}

func startupStudioRoot(testMode, configured string) (string, error) {
	root := strings.TrimSpace(configured)
	if testMode != "" && testMode != "1" {
		return "", fmt.Errorf("REEL_STUDIO_TEST_MODE 只接受 1")
	}
	if testMode == "1" {
		if root == "" {
			return "", fmt.Errorf("测试模式必须设置 REEL_STUDIO_DATA_DIR 为隔离数据目录")
		}
		if !filepath.IsAbs(root) {
			return "", fmt.Errorf("测试模式的 REEL_STUDIO_DATA_DIR 必须是绝对路径：%s", root)
		}
		home, err := os.UserHomeDir()
		if err != nil || strings.TrimSpace(home) == "" {
			return "", fmt.Errorf("无法确定 HOME，拒绝启动测试模式")
		}
		defaultRoot := filepath.Join(home, ".reel-kit", "studio-desktop")
		resolvedRoot, err := canonicalPath(root)
		if err != nil {
			return "", fmt.Errorf("解析测试数据目录失败：%w", err)
		}
		resolvedDefault, err := canonicalPath(defaultRoot)
		if err != nil {
			return "", fmt.Errorf("解析默认工作台目录失败：%w", err)
		}
		if sameOrWithinPath(resolvedRoot, resolvedDefault) {
			return "", fmt.Errorf("测试数据目录不能等于默认工作台或位于其中")
		}
		return root, nil
	}
	if root != "" && filepath.IsAbs(root) {
		return root, nil
	}
	return DefaultStudioRoot(), nil
}

func sameOrWithinPath(path, parent string) bool {
	path = filepath.Clean(path)
	parent = filepath.Clean(parent)
	for current := path; ; current = filepath.Dir(current) {
		if samePath(current, parent) {
			return true
		}
		if filepath.Dir(current) == current {
			return false
		}
	}
}

func samePath(left, right string) bool {
	leftInfo, leftErr := os.Stat(left)
	rightInfo, rightErr := os.Stat(right)
	if leftErr == nil && rightErr == nil && os.SameFile(leftInfo, rightInfo) {
		return true
	}
	if runtime.GOOS == "darwin" {
		return strings.EqualFold(left, right)
	}
	return left == right
}

func canonicalPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	current := filepath.Clean(abs)
	var suffix []string
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return filepath.Clean(resolved), nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", err
		}
		suffix = append(suffix, filepath.Base(current))
		current = parent
	}
}
