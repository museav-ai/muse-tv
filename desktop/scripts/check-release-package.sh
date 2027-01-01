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
  if command -v python3 >/dev/null 2>&1; then
    python=(python3 -I)
  elif command -v python >/dev/null 2>&1; then
    python=(python -I)
  elif command -v py >/dev/null 2>&1; then
    python=(py -3 -I)
  else
    printf '正式包检查需要 Python 3：%s\n' "$archive" >&2
    exit 1
  fi
  has_marker=$("${python[@]}" - "$archive" <<'PY'
import sys, zipfile
try:
    with zipfile.ZipFile(sys.argv[1]) as archive:
        found = any(name.endswith("muse-tv.app/Contents/Resources/muse-tv-test-mode") for name in archive.namelist())
except Exception as error:
    print(error, file=sys.stderr)
    raise SystemExit(2)
print("true" if found else "false")
PY
) || { printf '无法读取 ZIP：%s\n' "$archive" >&2; exit 1; }
  if [[ "$has_marker" == true ]]; then
    printf '正式 ZIP 不能包含测试模式标记：%s\n' "$archive" >&2
    exit 1
  fi
done
