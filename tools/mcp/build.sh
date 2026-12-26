#!/usr/bin/env bash
# 构建 dingdong-mobile-range-mcp 多平台二进制到 tools/mcp/tmp/build/<os>-<arch>/。
# 用法：bash build.sh            # 构建全部（linux/amd64 + windows/amd64 + darwin/amd64 + darwin/arm64）
#       bash build.sh linux/amd64 darwin/arm64
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
OUT_ROOT="$SCRIPT_DIR/tmp/build"

TARGETS=("$@")
if [ ${#TARGETS[@]} -eq 0 ]; then
    TARGETS=("linux/amd64" "windows/amd64" "darwin/amd64" "darwin/arm64")
fi

build_one() {
    local target="$1"
    local goos="${target%%/*}"
    local goarch="${target##*/}"
    local ext=""
    if [ "$goos" = "windows" ]; then
        ext=".exe"
    fi
    local out_dir="$OUT_ROOT/${goos}-${goarch}"
    local out_file="$out_dir/dingdong-mobile-range-mcp${ext}"
    mkdir -p "$out_dir"
    echo "==> building $goos/$goarch -> $out_file"
    (
        cd "$SCRIPT_DIR"
        CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
            go build -trimpath -ldflags "-s -w" -o "$out_file" .
    )
    ls -lh "$out_file"
}

for target in "${TARGETS[@]}"; do
    build_one "$target"
done
echo "done: ${TARGETS[*]} -> $OUT_ROOT"
