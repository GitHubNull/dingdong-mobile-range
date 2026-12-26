# 叮咚移动端抓包测试靶场（Dingdong Mobile Range）

专门用来测试 **[叮咚（Dingdong）](https://github.com/GitHubNull/rustDingdong)** 等 HTTP(S) 抓包代理对「移动端客户端 × 服务端」组合的抓包能力与暴露缺陷的独立配套靶场。

- **服务端**：Go 编写（单二进制、内嵌 H5 面板、`vendor/` 离线可构建），覆盖基础 HTTP(S)、WebSocket、gRPC、SSE、HTTP/2(h2c/TLS) 与反抓包对抗场景；内置 **AI 代理 CLI 控制面**（`/cli/v1/*` + 同二进制 CLI 子命令），支持本机免 token 与远程 token 鉴权。
- **移动客户端**：同一套测试场景用三种技术栈各实现一遍，并内置**代理策略、证书信任策略（含证书绑定）、mTLS、忽略 SSL 错误**等开关，方便逐项对照「哪些能抓到、哪些抓不到、为什么」：
  1. **原生客户端**：Android（Kotlin + OkHttp）；预留了 iOS 原生骨架目录与 Swift 接口协议，后续可扩展。
  2. **H5 套壳客户端**：原生 Android WebView 加载服务端 H5 页面，带 SSL 错误放行、混合内容放行、WebView 与 OkHttp 对比请求。
  3. **Flutter 客户端**：基于 `dart:io`（`HttpClient` / `WebSocket`）实现，含 Android 与 iOS 工程目录，原生暴露 `findProxy` 代理行为与 `SecurityContext` 证书绑定。

> 本项目仅面向自有设备与已获授权的测试目标。使用前请阅读 [法律免责声明](DISCLAIMER.md)。

## 快速开始

```bash
# 1. 启动服务端（默认监听 0.0.0.0：HTTP 18081、HTTPS 18443、mTLS 18444）
make dev
# 或指定仅本机：./scripts/dev.sh -host 127.0.0.1

# 2. 浏览器预览 H5 面板（H5 套壳客户端加载的就是这个页面）
#    打开 http://127.0.0.1:18081/

# 3. 构建客户端 APK 到 tmp/build/
make build-android   # native-android-debug.apk + webview-android-debug.apk
make build-flutter   # flutter-debug.apk（含 analyze + test）

# 4. 安装到模拟器或真机
adb install -r tmp/build/native-android-debug.apk
```

在手机上用叮咚抓包时：
1. 电脑启动叮咚代理（默认 `127.0.0.1:8080`），确认监听局域网地址或开启手机可达的监听。
2. 手机 Wi-Fi 代理指向 `<电脑局域网IP>:8080`（或在客户端里把「代理模式」切到「自定义代理」直接指定叮咚地址端口）。
3. 客户端默认 Host 为 `10.0.2.2`（Android 模拟器访问宿主机的别名）；**真机请把 Host 改成电脑的局域网 IP**（如 `192.168.31.x`）。
4. HTTPS 抓不到时，按「从简单到困难」切换证书信任策略对照：`insecure`（必通）→ `user_ca`（信任用户 CA）→ `system`（Android 7+ 默认不信用户 CA）→ `pin_ca` / `pin_spki`（证书绑定拦截 MITM）→ `mTLS`（双向 TLS）。

详细步骤见 [01-快速开始](doc/usage/human/01-快速开始.md)。

## 仓库结构

```
src/
  server/                  # Go 服务端（cmd/server、cmd/certgen、gen/rangev1、web/ 内嵌 H5、proto/）
  client-native-android/   # 原生 Android 客户端（Kotlin + OkHttp）
  client-native-ios/       # iOS 原生预留骨架（Swift Package DDRangeCore 接口协议，待 macOS 实现 UI）
  client-webview-android/  # H5 套壳客户端（原生 WebView）
  client-flutter/          # Flutter 客户端（含 android/ 与 ios/ 工程）
  shared/certs/            # 测试 CA、服务端/客户端证书、mTLS PKCS12 与 SPKI pin（公开测试材料）
doc/
  usage/human/             # 面向人类的使用教程（01 快速开始 → 02 场景手册 → 03 反抓包对抗）
  usage/ai/                # 面向 AI 代理的使用速查
  dev/human/               # 面向人类的开发维护教程（01 导览 → 02 服务端 → 03 客户端 → 04 测试维护）
  dev/ai/                  # 面向 AI 代理的开发契约（contracts.md）与维护指南
scripts/                   # 构建、测试、证书生成、proto 生成脚本
test/                      # 外部黑盒集成测试（独立 Go module，直接起服务端二进制测试）
tmp/                       # 临时产物、二进制与日志（不入 git）
```

## 测试场景一览

| 分类 | 代表场景 | 抓包看点 |
|---|---|---|
| 基础 HTTP(S) | REST 方法回显、JSON、表单、Multipart 上传、PNG/二进制下载、状态码、重定向、Cookie、Basic/Bearer/API Key | 代理改包比对（`/api/v1/echo` 返回请求体 SHA-256）、附件名与二进制展示 |
| 编码与流式 | gzip、deflate、chunked 分段 Flush、SSE 长连接、慢响应（3s–30s）、大响应（最大 50MB） | 代理是否缓冲流式响应导致 SSE/chunked「一次性吐出」、解压展示、超时行为 |
| WebSocket | echo（文本+二进制）、聊天广播、心跳 ping/pong、子协议协商；支持 ws 与 wss | 叮咚 WS 帧捕获、拦截、二进制帧展示与 wss 握手证书信任 |
| gRPC | `dd.range.v1.Range` 四方法（一元、服务端流、客户端流、双向流）+ gRPC Health，HTTPS :18443 | HTTP/2 下 gRPC 的 HTTP/1.1 降级/透传/解析能力（可先用 `grpcurl` 或测试脚本造流） |
| 证书与代理对抗 | 系统信任 vs 用户 CA、CA 绑定、SPKI pin、忽略证书、NO_PROXY 直连、显式代理、mTLS 双向认证、代理特征头检测 | 定位「为什么 App 抓不到包」的根因（不走代理 / 不信任 CA / pinning / 双向 TLS） |
| 应用层校验对抗 | UA 白名单、签名头校验（`sha256(token\|dd-salt)`） | 叮咚重放时 UA 修改、签名过期导致的 403，及配合流水线/重签节点的场景 |

## 常用命令

- `make dev`：启动服务端（默认端口 18081 / 18443 / 18444）
- `make build-server`：交叉编译 Linux / Windows / macOS 服务端到 `tmp/build/`（注入 `prod` 档位，CLI 控制面默认关闭）
- `make test`：运行 Go 单测、`test/` 外部黑盒集成测试、单文件行数（≤500）门禁
- `make build-android` / `make build-flutter`：构建移动端 APK 到 `tmp/build/`
- `make certs`：重新生成测试证书（注意需同步更新客户端内嵌 CA）

## AI 代理 CLI 控制面

服务端二进制 `range-server` 同时提供 HTTP 控制面（`GET /cli/v1/status`、`POST /cli/v1/invoke`）与同二进制 CLI 客户端，供 AI 代理调用靶场能力（命令：`status`、`health`、`scenarios`、`records`、`records_reset`）；业务端点（`/api/v1/*`、`/ws/*`、gRPC、H5）保持不变。

- **默认开关**：开发构建（`scripts/dev.sh` / `go run`）默认开启；生产构建（`scripts/build-server.sh`、CI 发版流水线注入 `-X dingdong-mobile-range/server/internal/buildinfo.Mode=prod`）默认关闭，可用 `-cli on` 或 `DINGDONG_CLI=1` 显式开启。关闭时 `/cli/v1/*` 返回 `403 cli_disabled`，业务端点仍正常。
- **本机 / 远程鉴权**：本机回环 `127.0.0.1`/`::1` 免 token；**`-host` 默认 `0.0.0.0`，局域网访问与 Android 模拟器 `10.0.2.2` 都是非回环来源，必须配置 `remoteEnabled` + ≥16 字符 token 并携带 `Authorization: Bearer <token>`**（否则 `401 unauthorized` / `403 forbidden`）。任何带非空 `Origin` 头的控制面请求返回 `403 origin_forbidden`，且不下发 CORS 头。
- **配置**：优先级 启动参数 > 环境变量 > 配置文件 > 构建默认。YAML（`version: 1`、`enabled`、`remoteEnabled`、`remoteToken`）路径 `-cli-config` > `DINGDONG_CLI_CONFIG` > `<os.UserConfigDir()>/dingdong/mobile-range/cli.yaml`（缺文件用默认）。参数 `-cli auto|on|off`、`-cli-config`、`-cli-token`、`-cli-token-file`、`-cli-remote`（支持 `-cli-remote=false`）；环境变量 `DINGDONG_CLI`、`DINGDONG_CLI_REMOTE`、`DINGDONG_CLI_TOKEN`、`DINGDONG_CLI_CONFIG`。`remoteEnabled=true` 但 token 去空白长度 <16（或显式 `-cli-remote` 无有效 token）启动报错并 exit 2。
- **审计与记录**：每次控制面调用（含拒绝）输出 `cli_audit command=... source=local|<IP> ok=... errorCode=... durationMs=...`（不记录 args/body/token）；容量 200 的内存记录环记录非 `/cli/*` 业务请求摘要，`records` 查看、`records_reset` 清空。

```bash
# 本机开发态
./tmp/build/range-server status
./tmp/build/range-server doctor
./tmp/build/range-server info
./tmp/build/range-server invoke health
./tmp/build/range-server records --limit 20
./tmp/build/range-server request GET /api/v1/health
./tmp/build/range-server request POST /api/v1/echo --json '{"hello":"dd"}'
./tmp/build/range-server token

# 远程访问（局域网 / 模拟器 10.0.2.2）：服务端显式开启并配置 token，客户端携带 token
./tmp/build/range-server -host 0.0.0.0 -cli-remote -cli-token "$TOKEN"
./tmp/build/range-server status --endpoint http://192.168.31.94:18081 --token "$TOKEN"
```

CLI 全局参数：`--endpoint/-e`、`--token`、`--token-file`、`--pretty`、`--timeout-ms`（默认 15000）、`--ca`、`--insecure`、`--client-cert`、`--client-key`；环境变量 `DINGDONG_CLI_ENDPOINT`、`DINGDONG_CLI_TOKEN`、`DINGDONG_CLI_TOKEN_FILE`；默认 endpoint `http://127.0.0.1:18081`。成功 stdout 单个 JSON，失败 stderr JSON；退出码 0 成功 / 1 服务端或命令错误 / 2 参数或未知命令 / 3 鉴权或远程拒绝 / 4 连接·发现·超时。详见 [接口契约 §10](doc/dev/ai/contracts.md) 与 [AI 使用速查 §5](doc/usage/ai/01-usage-ai-reference.md)。

## 文档导航

- 使用教程（人类）：[doc/usage/human/](doc/usage/human/01-快速开始.md)
- 开发维护教程（人类）：[doc/dev/human/](doc/dev/human/01-架构与仓库导览.md)
- AI 代理参考：[AGENTS.md](AGENTS.md)、[接口契约](doc/dev/ai/contracts.md)

## 许可证与免责声明

- 许可证：GNU Affero General Public License v3.0（见 [LICENSE](LICENSE)）。
- 免责声明：[中文](DISCLAIMER.md) / [English](DISCLAIMER.en.md)。

## CI 构建与发版

仓库内置 GitHub Actions 发版流水线 [`.github/workflows/release.yml`](.github/workflows/release.yml)：

- 触发：推送语义化版本 tag（`v*`），tag 含 `-beta` 等预发布后缀时自动标记为 GitHub **Prerelease**；也可在 Actions 页手动 `workflow_dispatch` 指定已存在的 tag。
- 流程：先跑 `./scripts/test.sh`（Go 单测、黑盒集成测试、gofmt 与行数门禁），通过后并行构建：
  - Go 服务端五平台压缩包（`linux/amd64`、`linux/arm64`、`windows/amd64`、`darwin/amd64`、`darwin/arm64`），包内附 `src/shared/certs` 测试证书，解压后运行 `./range-server` 即可；单二进制同时包含 `/cli/v1/*` 控制面与 CLI 客户端（Release 为 `prod` 构建，控制面默认关闭，需 `-cli on` 或 `DINGDONG_CLI=1` 开启；流水线会对 Linux 生产包执行默认关闭 + `-cli on` + CLI 客户端冒烟）；
  - Native / WebView / Flutter 三个 Android `release` APK（arm64）。
- APK 签名：仓库配置 `ANDROID_KEYSTORE_BASE64` / `ANDROID_KEYSTORE_PASSWORD` / `ANDROID_KEY_PASSWORD` / `ANDROID_KEY_ALIAS` 四个 Secrets 时用正式 keystore 签名（Gradle 读取各工程根目录 `key.properties`，未配置 Secrets 时自动回落 debug 签名，方便本地直接运行）。`key.properties` 与 `*.keystore` 已被 `.gitignore` 忽略，严禁提交。
- 版本注入：CI 以 tag 注入 APK `versionName`（Flutter 同时注入 `--build-name` 与 run_number `build-number`），无需手改各客户端默认版本号；产物末尾生成 `SHA256SUMS` 并发布到 GitHub Release。
