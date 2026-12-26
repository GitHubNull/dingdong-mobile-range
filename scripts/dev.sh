#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export PATH="/home/wgh/dev_env/go/go/bin:$PATH"

exec go run -mod=vendor -C "$REPO_ROOT/src/server" ./cmd/server "$@"
