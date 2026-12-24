#!/usr/bin/env bash
# 对 43f4ec2..9c1bd876 批次改动的全部 Go 包补跑 go test -race（不含 integration 标签，
# DB 专用用例在无 DSN 时自行 skip）。输出完整落日志。
set -uo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO="$HERE/guliangiam"
cd "$REPO"

mapfile -t DIRS < "$HERE/logs/11-race-packages.txt"
ARGS=()
for d in "${DIRS[@]}"; do
  [ -n "$d" ] && [ -d "$d" ] && ARGS+=("./$d")
done
echo "race package dirs: ${#ARGS[@]}"
go test -race -count=1 -timeout 20m "${ARGS[@]}"
rc=$?
echo "RACE_RC=$rc"
exit "$rc"
