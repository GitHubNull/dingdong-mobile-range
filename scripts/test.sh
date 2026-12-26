#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [ -d /home/wgh/dev_env/go/go/bin ]; then export PATH="/home/wgh/dev_env/go/go/bin:$PATH"; fi

echo "==> 1/3 Go 服务端单测与静态检查"
(cd "$REPO_ROOT/src/server" && find . -name '*.go' -not -path './vendor/*' -exec gofmt -l {} + | tee "$REPO_ROOT/tmp/gofmt.out")
if [ -s "$REPO_ROOT/tmp/gofmt.out" ]; then
  echo "存在未 gofmt 文件：" && cat "$REPO_ROOT/tmp/gofmt.out" && exit 1
fi
(cd "$REPO_ROOT/src/server" && go vet -mod=vendor ./... && go test -mod=vendor -count=1 ./...)

echo "==> 2/3 构建测试二进制并运行外部黑盒集成测试（test/）"
(cd "$REPO_ROOT/src/server" && go build -mod=vendor -o "$REPO_ROOT/tmp/range-server-test" ./cmd/server)
(cd "$REPO_ROOT/test" && RANGE_SERVER_BIN="$REPO_ROOT/tmp/range-server-test" go test -count=1 -timeout 120s -v ./...)

echo "==> 3/3 单文件行数门禁（<=500 行，生成文件除外）"
python3 - "$REPO_ROOT" <<'PY'
import os, sys
root = sys.argv[1]
skip_dirs = {'.git', 'vendor', 'build', '.gradle', '.dart_tool', 'node_modules', 'gen', '.idea', 'Pods'}
bad = []
for dp, dn, fn in os.walk(root):
    dn[:] = [d for d in dn if d not in skip_dirs]
    for f in fn:
        if not f.endswith(('.go', '.kt', '.dart', '.swift', '.java', '.xml', '.sh', '.py')):
            continue
        if f.endswith(('.pb.go', '_grpc.pb.go')) or f.startswith('Generated'):
            continue
        p = os.path.join(dp, f)
        with open(p, 'r', encoding='utf-8', errors='ignore') as fh:
            n = sum(1 for _ in fh)
        if n > 500:
            bad.append((p, n))
if bad:
    for p, n in bad:
        print(f"超限 {n} 行: {p}")
    sys.exit(1)
print("行数门禁通过")
PY
echo "全部测试通过"
