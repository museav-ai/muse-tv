#!/usr/bin/env bash
set -euo pipefail
pkg=${1:?用法：check-release-package.sh <包目录>}
marker="$pkg/muse-tv.app/Contents/Resources/muse-tv-test-mode"
if [[ -e "$marker" ]]; then
  printf '正式包不能包含测试模式标记：%s\n' "$marker" >&2
  exit 1
fi
shopt -s nullglob
archives=("$pkg"/muse-tv-*-darwin-arm64.zip)
shopt -u nullglob
if [[ ! -d "$pkg/muse-tv.app" || ! -e "$pkg/muse-tv.app/Contents/Info.plist" || ${#archives[@]} -eq 0 ]]; then
  printf '正式包缺少应用或 ZIP 归档：%s\n' "$pkg" >&2
  exit 1
fi
for archive in "${archives[@]}"; do
  listing=$(unzip -Z1 "$archive") || { printf '无法读取 ZIP：%s\n' "$archive" >&2; exit 1; }
  if printf '%s\n' "$listing" | rg -q '(^|/)muse-tv[.]app/Contents/Resources/muse-tv-test-mode$'; then
    printf '正式 ZIP 不能包含测试模式标记：%s\n' "$archive" >&2
    exit 1
  fi
done
