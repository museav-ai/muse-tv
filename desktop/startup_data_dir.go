package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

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
		return root, nil
	}
	if root != "" && filepath.IsAbs(root) {
		return root, nil
	}
	return DefaultStudioRoot(), nil
}
