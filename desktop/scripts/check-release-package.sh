#!/usr/bin/env bash
set -euo pipefail
pkg=${1:?用法：check-release-package.sh <包目录>}
marker="$pkg/muse-tv.app/Contents/Resources/muse-tv-test-mode"
if [[ -e "$marker" ]]; then
  printf '正式包不能包含测试模式标记：%s\n' "$marker" >&2
  exit 1
fi
