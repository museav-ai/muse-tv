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

func testDataRoot(configured, home string) (string, error) {
	if strings.TrimSpace(configured) == "" {
		configured = filepath.Join(home, "Library", "Application Support", "muse-tv-test")
	}
	return startupStudioRoot("1", configured)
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
		if resolvedRoot == resolvedDefault || strings.HasPrefix(resolvedRoot, resolvedDefault+string(filepath.Separator)) {
			return "", fmt.Errorf("测试数据目录不能等于默认工作台或位于其中")
		}
		return root, nil
	}
	if root != "" && filepath.IsAbs(root) {
		return root, nil
	}
	return DefaultStudioRoot(), nil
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
