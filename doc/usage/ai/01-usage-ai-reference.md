# 使用速查（面向 AI 代理）

给在本仓库执行「起靶场 → 装客户端/造流 → 配合叮咚抓包验证」任务的 AI 代理快速参考。
精确字段契约以 `doc/dev/ai/contracts.md` 与代码为准。

## 1. 启动与端口

- 构建并启动：
  ```bash
  cd /home/wgh/dev/cross_platform_app/dingdong-mobile-range
  ./scripts/build-server.sh     # 产物在 tmp/build/range-server
  ./tmp/build/range-server -host 0.0.0.0 > tmp/server.log 2>&1 &
  ```
  或开发态 `./scripts/dev.sh`（内部 `go run -mod=vendor`）。
- flags：`-host`（默认 `0.0.0.0`）、`-http-port`（18081）、`-https-port`（18443）、`-mtls-port`（18444）、`-cert-dir`（默认自动向上找 `src/shared/certs`）。
- 后台启动后检查端口与二进制 mtime（防旧进程假验证）：
  `ss -ltnp | grep -E '18081|18443|18444'`，用 `kill <pid>` 收尾，禁止 `pkill -f`。

## 2. 客户端产物与包名

构建产物复制到 `tmp/build/`：
- 原生 Android：`native-android-debug.apk`，包名 `com.dingdong.range.nativeapp`，主 Activity 默认 launcher。
- WebView 套壳：`webview-android-debug.apk`，包名 `com.dingdong.range.webview`。
- Flutter：`flutter-debug.apk`，包名 `com.dingdong.range.dd_mobile_range`。

安装：`adb install -r <apk>`。
连接地址：
- 模拟器默认 `10.0.2.2`（宿主机）；客户端 Host 输入框默认 `10.0.2.2`。
- USB 连接可用 `adb reverse tcp:18081 tcp:18081` 等让手机用 `127.0.0.1` 访问电脑服务端。
- 真机 Wi-Fi 填电脑局域网 IP（如 `192.168.31.94`）。

## 3. 无需手机即可造抓包流量的命令

假设叮咚代理在 `127.0.0.1:8080`（若代理监听局域网则 curl 也加 `-x`）：

```bash
# 走代理的基础 HTTP 流
curl -x http://127.0.0.1:8080 http://127.0.0.1:18081/api/v1/echo -d '{"hello":"dd"}' -H 'Content-Type: application/json'
curl -x http://127.0.0.1:8080 'http://127.0.0.1:18081/api/v1/chunked?chunks=5&interval_ms=200'
curl -x http://127.0.0.1:8080 -N 'http://127.0.0.1:18081/api/v1/sse?count=5&interval_ms=300'
curl -x http://127.0.0.1:8080 -v --http1.1 http://127.0.0.1:18081/ws/echo  # 完整握手用 test/ Go 客户端

# 通过 HTTP 代理 CONNECT 隧道发 HTTPS（-k 信任叮咚 MITM 证书）
curl -k -x http://127.0.0.1:8080 https://127.0.0.1:18443/api/v1/http2
```

运行外部黑盒测试（自动拉起独立端口的测试服务端，测完自动杀进程，不占用默认 18081）：
`make test` 或 `cd test && RANGE_SERVER_BIN=../tmp/range-server-test go test -v ./...`。

## 4. 抓包预期矩阵（判断缺陷 vs 预期行为）

| 场景 | 预期结果（非缺陷） | 若表现不同需排查 |
|---|---|---|
| HTTP 走系统/自定义代理 | 叮咚抓到明文 200 | 客户端是否直连模式、代理 IP 端口是否可达 |
| HTTPS + `insecure` | 叮咚抓到明文 200 | 客户端是否真的用了 insecure client |
| HTTPS + `user_ca`（已装叮咚用户 CA） | 叮咚抓到明文 200 | 叮咚根 CA 是否已导入手机用户证书区 |
| HTTPS + `system`（Android 7+，叮咚 CA 仅在用户区） | 抓不到明文，客户端报证书不受信任 | 若反而抓到了，检查系统证书区是否也装了 CA（如 root 自动安装工具） |
| HTTPS + `pin_ca` / `pin_spki` | 抓不到明文（即使 CA 在系统区，pin_spki 也拦） | 若 pin_ca 抓到明文，说明 pinning 校验实现被绕过或代理透传了未解密流量（看返回证书是靶场 CA 还是叮咚 CA） |
| WebView 默认（SSL 错误开关关） | WebView 取消加载，日志提示 handler.cancel | 打开「允许 SSL 错误」后应能加载且被抓 |
| mTLS 无客户端证书直连 :18444 | 握手失败 | 若成功说明 mTLS 配置失效（缺陷） |
| `proxy-check?block=1` 带 `Via` 头 | 403 `PROXY_DETECTED` | 若 200 说明代理剥掉了 Via 或请求绕过代理直连 |
