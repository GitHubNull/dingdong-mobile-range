#!/usr/bin/env bash
# 通过指定代理向靶场发送一组典型请求，方便在没有手机客户端时先在抓包工具里造流量。
# 用法: ./scripts/capture-demo.sh [代理地址:端口] [靶场主机IP]
set -euo pipefail

PROXY="${1:-127.0.0.1:8080}"
HOST="${2:-127.0.0.1}"

echo "使用代理 $PROXY 向靶场 $HOST 发送示例流量..."
curl -sS -x "http://$PROXY" "http://$HOST:18081/api/v1/health" && echo
curl -sS -x "http://$PROXY" -X POST "http://$HOST:18081/api/v1/json/echo" -H 'Content-Type: application/json' -d '{"demo":"capture","n":123}' && echo
curl -sS -x "http://$PROXY" "http://$HOST:18081/api/v1/echo?source=curl-demo" -H 'User-Agent: DDRange/1.0' -o /dev/null -w "echo status=%{http_code}\n"
curl -sS -x "http://$PROXY" -k "https://$HOST:18443/api/v1/http2" -w "\nhttps status=%{http_code}\n" || echo "HTTPS 代理抓包未通过（可检查叮咚 CA 与证书策略）"
