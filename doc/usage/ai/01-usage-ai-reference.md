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
- flags：`-host`（默认 `0.0.0.0`）、`-http-port`（18081）、`-https-port`（18443）、`-mtls-port`（18444）、`-cert-dir`（默认自动向上找 `src/shared/certs`）；CLI 控制面 flags 见 §5。
- 后台启动后检查端口与二进制 mtime（防旧进程假验证）：
  `ss -ltnp | grep -E '18081|18443|18444'`，用 `kill <pid>` 收尾，禁止 `pkill -f`。
- 开发态（`./scripts/dev.sh` / `go run`）默认开启 CLI 控制面；`./scripts/build-server.sh` 与 CI 发版构建注入 `prod` 档位，默认关闭 CLI 控制面（可用 `-cli on` 或 `DINGDONG_CLI=1` 显式开启）。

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

## 5. AI 代理 CLI 控制面（同一 `range-server` 二进制）

服务端提供控制面 `GET /cli/v1/status`、`POST /cli/v1/invoke`，同一二进制也可直接当 CLI 客户端使用（首个参数为已知子命令时不启动服务）。精确契约见 `doc/dev/ai/contracts.md` §10。

### 5.1 控制面访问规则（本机免 token，远程必须 token）

- 回环来源（`127.0.0.1` / `::1`）调用 `/cli/v1/*` 免 token。
- **`-host` 默认 `0.0.0.0`**：通过局域网 IP 或 Android 模拟器 `10.0.2.2` 访问都是非回环来源，必须同时：
  1. 服务端开启远程访问并提供有效 token（去空白至少 16 字符）：`-cli-remote -cli-token "$TOKEN"`（或 env/配置）；
  2. 请求带 `Authorization: Bearer <token>`。
  否则：缺 Authorization 返回 `401 unauthorized`；token 错、远程未开启或配置无效返回 `403 forbidden`。
- 任何带非空 `Origin` 头的 `/cli/v1/*` 请求返回 `403 origin_forbidden`，且控制面响应不携带 CORS 头。
- prod 构建默认关闭控制面：关闭时 `/cli/v1/*` 返回 `403 cli_disabled`（业务 `/api/v1/*` 等仍正常）；可用 `-cli on` / `DINGDONG_CLI=1` / 配置文件 `enabled: true` 开启。
- 远程开启但 token 无效（或显式 `-cli-remote` 无有效 token）时服务端启动失败：stderr 报错并退出码 2。

配置示例（`<os.UserConfigDir()>/dingdong/mobile-range/cli.yaml`，也可用 `-cli-config` / `DINGDONG_CLI_CONFIG` 指定）：

```yaml
version: 1
enabled: true
remoteEnabled: true
remoteToken: "替换为至少16字符的token"
```

优先级：启动参数 > 环境变量 > 配置文件 > 构建默认。
参数：`-cli auto|on|off`、`-cli-config`、`-cli-token`、`-cli-token-file`、`-cli-remote`（`-cli-remote=false` 关闭）。
环境变量：`DINGDONG_CLI=1|0|true|false|on|off`、`DINGDONG_CLI_REMOTE=1|0`、`DINGDONG_CLI_TOKEN`、`DINGDONG_CLI_CONFIG`。

### 5.2 CLI 子命令示例

```bash
# 生成远程 token（32 字节 base64url 无填充）
TOKEN=$(./tmp/build/range-server token | python3 -c 'import sys,json;print(json.load(sys.stdin)["token"])')

# 本机开发态（默认 127.0.0.1:18081）
./tmp/build/range-server status
./tmp/build/range-server doctor
./tmp/build/range-server info
./tmp/build/range-server invoke health
./tmp/build/range-server invoke scenarios
./tmp/build/range-server invoke records --args '{"limit":5}'
./tmp/build/range-server records --limit 5
./tmp/build/range-server records_reset
./tmp/build/range-server request GET /api/v1/health
./tmp/build/range-server request POST /api/v1/echo --json '{"hello":"dd"}'
./tmp/build/range-server request POST /api/v1/form --data @form.txt

# HTTPS / mTLS（自定义 CA、客户端证书）
./tmp/build/range-server status --endpoint https://127.0.0.1:18443 --ca src/shared/certs/ca.crt
./tmp/build/range-server status --endpoint https://127.0.0.1:18444 \
  --ca src/shared/certs/ca.crt --client-cert src/shared/certs/client.crt --client-key src/shared/certs/client.key
# 自签/未知证书调试可加 --insecure

# 远程（例如局域网 IP / Android 模拟器 10.0.2.2）
./tmp/build/range-server -host 0.0.0.0 -cli-remote -cli-token "$TOKEN" &
./tmp/build/range-server status --endpoint http://192.168.31.94:18081 --token "$TOKEN"
./tmp/build/range-server doctor -e http://10.0.2.2:18081 --token "$TOKEN"
# 或使用环境变量 DINGDONG_CLI_ENDPOINT / DINGDONG_CLI_TOKEN / DINGDONG_CLI_TOKEN_FILE
```

全局参数：`--endpoint/-e`、`--token`、`--token-file`、`--pretty`、`--timeout-ms`（默认 15000）、`--ca`、`--insecure`、`--client-cert`、`--client-key`；默认 endpoint 为 `http://127.0.0.1:18081`。`invoke` 的 `--args` 支持字面 JSON、`@file`、`-`（stdin）。

输出/退出码：成功 stdout 单个 JSON（默认紧凑，`--pretty` 缩进）；失败 stderr JSON `{"ok":false,"error":{"code":"...","message":"..."}}`；退出码 `0` 成功、`1` 服务端/命令错误、`2` 参数或未知命令、`3` 鉴权/远程拒绝、`4` 连接/发现/超时。token 不进日志、URL、输出。

### 5.3 请求记录与审计

- 服务端中间件维护容量 200 的内存记录环，记录非 `/cli/*` 的业务 HTTP 请求摘要 `{method,path,status,durationMs,timestamp}`（不含请求体/敏感头）；用 `records` 查看、`records_reset` 清空。
- 每次控制面调用（含拒绝）日志输出 `cli_audit command=... source=local|<remoteIP> ok=... errorCode=... durationMs=...`，不记录 args/body/token。
