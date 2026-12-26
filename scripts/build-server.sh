#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [ -d /home/wgh/dev_env/go/go/bin ]; then export PATH="/home/wgh/dev_env/go/go/bin:$PATH"; fi
mkdir -p "$REPO_ROOT/tmp/build"

LDFLAGS="-s -w -X dingdong-mobile-range/server/internal/buildinfo.Mode=prod"

(cd "$REPO_ROOT/src/server" && \
  CGO_ENABLED=0 go build -mod=vendor -trimpath -ldflags "$LDFLAGS" -o "$REPO_ROOT/tmp/build/range-server" ./cmd/server && \
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -mod=vendor -trimpath -ldflags "$LDFLAGS" -o "$REPO_ROOT/tmp/build/range-server.exe" ./cmd/server && \
  CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -mod=vendor -trimpath -ldflags "$LDFLAGS" -o "$REPO_ROOT/tmp/build/range-server-darwin-arm64" ./cmd/server)

echo "服务端二进制已输出到 $REPO_ROOT/tmp/build/"
