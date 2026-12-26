#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export PATH="/home/wgh/dev_env/protoc/bin:/home/wgh/dev_env/go/go_path/bin:/home/wgh/dev_env/go/go/bin:$PATH"

mkdir -p "$REPO_ROOT/src/server/gen/rangev1"
tmp_gen="$REPO_ROOT/tmp/proto-gen"
mkdir -p "$tmp_gen"
(cd "$tmp_gen" && protoc --go_out=. --go_opt=paths=source_relative \
  --go-grpc_out=. --go-grpc_opt=paths=source_relative \
  -I "$REPO_ROOT/src/server" "$REPO_ROOT/src/server/proto/range.proto")
cp "$tmp_gen/proto/range.pb.go" "$tmp_gen/proto/range_grpc.pb.go" "$REPO_ROOT/src/server/gen/rangev1/"
rm -rf "$tmp_gen"
echo "已更新 src/server/gen/rangev1/"
