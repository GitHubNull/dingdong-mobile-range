#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export PATH="/home/wgh/dev_env/go/go/bin:$PATH"

(cd "$REPO_ROOT/src/server" && go run -mod=vendor ./cmd/certgen -out "$REPO_ROOT/src/shared/certs" "$@")

# 指定 PBE-SHA1-3DES + SHA1 MAC：OpenSSL 3 默认 PBES2/AES-256-CBC 在 Android 11 自带 KeyStore 会报 1.2.840.113549.1.5.12 解密失败
openssl pkcs12 -export \
  -out "$REPO_ROOT/src/shared/certs/client.p12" \
  -inkey "$REPO_ROOT/src/shared/certs/client.key" \
  -in "$REPO_ROOT/src/shared/certs/client.crt" \
  -certfile "$REPO_ROOT/src/shared/certs/ca.crt" \
  -keypbe PBE-SHA1-3DES -certpbe PBE-SHA1-3DES -macalg sha1 \
  -passout pass:range123 -name dd-range-client

echo "提示：CA 若重新生成，请同步更新 Android/Flutter 源码内嵌的 CA 常量与 res/raw/client.p12 后重新构建客户端。"
