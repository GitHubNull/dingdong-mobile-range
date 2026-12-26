# Changelog

格式基于 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循语义化版本。

## [0.1.0] - 2026-12-26

### Added

- **AI 代理 CLI 控制面**：服务端新增 `GET /cli/v1/status`、`POST /cli/v1/invoke`（命令 `status`/`health`/`scenarios`/`records`/`records_reset`），业务端点保持不变；控制面绕过 `/api/v1/*` 的 CORS 中间件，禁止携带 `Origin` 头（403 `origin_forbidden`）。
- **默认开关与构建档位**：新增 `internal/buildinfo`（`Mode=dev|prod`）；开发构建默认开启 CLI 控制面，生产构建（`scripts/build-server.sh` 与 `.github/workflows/release.yml` 注入 `-X .../buildinfo.Mode=prod`）默认关闭，可用 `-cli on` / `DINGDONG_CLI=1` / 配置文件显式开启；关闭时 `/cli/v1/*` 返回 `403 cli_disabled`，业务端点仍正常。
- **配置与远程鉴权**：支持 YAML 配置（`version`/`enabled`/`remoteEnabled`/`remoteToken`，默认 `<os.UserConfigDir()>/dingdong/mobile-range/cli.yaml`）、参数 `-cli auto|on|off`、`-cli-config`、`-cli-token`、`-cli-token-file`、`-cli-remote`、环境变量 `DINGDONG_CLI` / `DINGDONG_CLI_REMOTE` / `DINGDONG_CLI_TOKEN` / `DINGDONG_CLI_CONFIG`，优先级 参数 > 环境变量 > 配置 > 构建默认；回环来源免 token，非回环（含 `0.0.0.0` 下的局域网 / 模拟器 `10.0.2.2`）必须 `remoteEnabled` + 去空白 ≥16 字符 token 并带 `Authorization: Bearer <token>`（常量时间比较）；无效远程配置启动报错退出码 2；拒绝也记录结构化 `cli_audit` 日志（不含 args/body/token）。
- **同二进制 CLI 客户端**：首个参数为 `doctor`/`info`/`status`/`scenarios`/`records`/`records_reset`/`request`/`invoke`/`token`/`help` 时进入客户端模式；支持 `--endpoint/-e`、`--token`、`--token-file`、`--pretty`、`--timeout-ms`、`--ca`、`--insecure`、`--client-cert`、`--client-key` 及环境变量 `DINGDONG_CLI_ENDPOINT`/`DINGDONG_CLI_TOKEN`/`DINGDONG_CLI_TOKEN_FILE`，输出 JSON 与退出码 0/1/2/3/4；`token` 离线生成 32 字节 base64url token。
- **发布流程 CLI 补齐**：Release 工作流新增 Linux 生产包 CLI 冒烟（默认关闭时 `/cli/v1/status` 返回 `403 cli_disabled`；`-cli on` 后控制面 200 且同二进制 CLI 客户端 `status` 成功）；Release Notes 新增「AI 代理 CLI 控制面」说明（默认关闭、开启方式、远程 token 要求），README 发版章节同步。
- **内存请求记录环**：容量 200，记录非 `/cli/*` 业务 HTTP 请求摘要 `{method,path,status,durationMs,timestamp}`，`records` 查询（支持 `limit`）、`records_reset` 清空。
- 新增 YAML 依赖 `gopkg.in/yaml.v3`（已 `go mod tidy` / `go mod vendor`），补充 `internal/cli/*_test.go`、`internal/httpserver/cli_test.go` 与 `test/cli_test.go`。
- 文档同步：`AGENTS.md`、`doc/dev/ai/contracts.md`、`doc/dev/ai/01-architecture.md`、`doc/usage/ai/01-usage-ai-reference.md`、`README.md`。

- Go 靶场服务端（`src/server`，HTTP/h2c `:18081`、HTTPS `:18443`、mTLS `:18444`）：基础 HTTP(S)/JSON/表单/上传下载/gzip/deflate/大响应/慢响应/重定向/Cookie/ETag/压缩流，SSE 与 WebSocket（Echo/心跳/Chat/子协议），反抓包对抗（代理痕迹检测、UA 过滤、签名头校验、SSL Pinning 场景），HTTP/2 与 gRPC 场景，Go 单测与 `test/` 外部黑盒集成测试。
- 三个 Android 客户端：原生 Kotlin OkHttp（`src/client-native-android`）、原生 WebView 套壳（`src/client-webview-android`，支持 SSL 错误开关、注入 fetch、OkHttp 对比）、Flutter（`src/client-flutter`）；iOS 原生预留目录与接口骨架（`src/client-native-ios`）。
- Native 客户端二进制预览对不可打印字节使用 `\xNN` 转义，避免 NUL 字符导致 Android `uiautomator` XML 解析失败。
- 移除三个 Android 工程 `gradle.properties` 中写死本机路径的 `org.gradle.java.home`，改由环境 `JAVA_HOME` 决定 JDK（修复 GitHub Actions runner 上找不到该路径导致 Gradle 启动失败）。
- CI 发版流水线 `.github/workflows/release.yml`：推送语义化 tag（含 `-beta` 等预览后缀自动标为 GitHub Prerelease）自动运行测试门禁，交叉编译五平台服务端压缩包并构建三个正式签名（或本地回落 debug）的 Android APK，生成 `SHA256SUMS` 并发布 GitHub Release。
