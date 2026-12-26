# 接口契约（唯一权威）

本文件是服务端、原生 Android、WebView H5 套壳、Flutter、iOS 预留骨架、外部测试之间对齐的**唯一权威契约**。
任何端修改契约，必须同步修改本文件、服务端实现与 `test/` 测试。

## 1. 监听端口与协议

服务端二进制：`src/server`（Go module `dingdong-mobile-range/server`），入口 `src/server/cmd/server`。

| 监听 | 默认端口 | 协议与说明 |
|---|---|---|
| HTTP | `:18081` | HTTP/1.1 + **h2c**（`golang.org/x/net/http2/h2c` 包装，支持 HTTP/2 prior-knowledge 明文）。承载 REST + H5 + WebSocket |
| HTTPS | `:18443` | TLS 1.2/1.3，ALPN `h2` + `http/1.1`，证书为 `src/shared/certs/server.crt`。承载 REST + WebSocket(wss) + **gRPC（h2，`grpcServer.ServeHTTP` 分流：`r.ProtoMajor == 2 && strings.HasPrefix(r.Header.Get("Content-Type"), "application/grpc")`）** |
| mTLS | `:18444` | TLS 双向认证（`ClientAuth: tls.RequireAndVerifyClientCert`，ClientCAs 为 `ca.crt`），ALPN `h2` + `http/1.1`。承载 REST + WebSocket（用于测试双向 TLS 透传与解密） |

- 绑定地址默认 `0.0.0.0`（便于真机局域网访问），flag `-host` 可改（如 `127.0.0.1`）。
- flags：`-host`（默认 `0.0.0.0`）、`-http-port`（18081）、`-https-port`（18443）、`-mtls-port`（18444）、`-cert-dir`（默认向上查找包含 `src/shared/certs/ca.crt` 的目录后取其 `src/shared/certs`）；AI CLI 控制面 flags：`-cli auto|on|off`、`-cli-config`、`-cli-token`、`-cli-token-file`、`-cli-remote`（见 §10）。
- 三个端口全部启用，启动日志打印实际监听地址；`/cli/v1/*` 控制面在 HTTP/HTTPS/mTLS 三个监听器上均可用（与业务端点共享 `httpserver.App` 路由，但绕过 CORS 中间件）。
- HTTP/2 明文 h2c 注意：`h2c.NewHandler` 不得吞掉 `Upgrade: websocket` 的普通 HTTP/1.1 请求（gorilla/websocket 标准升级流程必须可用）。

## 2. 证书与材料（位于 `src/shared/certs/`，已生成并提交）

| 文件 | 用途 |
|---|---|
| `ca.crt` / `ca.key` | 靶场自签根 CA `CN=DingdongMobileRangeCA`（ECDSA P-256，10 年） |
| `server.crt` / `server.key` | 服务端证书（SAN 含 `DNS:localhost`、`DNS:dingdong-range.local`、自动探测的本机局域网 IPv4、`127.0.0.1`、`::1`、模拟器宿主机别名 `10.0.2.2`） |
| `client.crt` / `client.key` | mTLS 客户端证书（`CN=dd-range-client`，ExtKeyUsage ClientAuth） |
| `pins.txt` | 服务端证书 SPKI pin，格式 `sha256/<base64>`（单行），供 OkHttp `CertificatePinner` 与原生 pinning 使用 |

重新生成：`scripts/gen-certs.sh [--ips <逗号分隔额外IP>]`（调用 `src/server/cmd/certgen`，默认重新生成 CA 与全部证书；若传 `--ips` 只想补 SAN 而**不更换 CA/私钥**，传 `-reuse-ca`，客户端内嵌 CA 与 pin 无需改动；若重新生成了 CA，则需同步更新三个客户端内嵌的 `ca.crt`/`pins.txt`——它们均内嵌在源码或资源中而非运行时读仓库路径）。

## 3. 通用响应约定

- JSON 响应 `Content-Type: application/json; charset=utf-8`。
- 业务失败返回结构化 JSON：`{"ok": false, "error": {"code": "...", "message": "..."}}` + 合适 4xx，禁止 panic/裸 500。
- `GET /api/v1/health` → `200 {"ok":true,"service":"dingdong-mobile-range","version":"0.1.0","time":"<RFC3339>"}`

## 4. REST 接口清单（三个监听端口均挂载同一 REST mux）

### 4.1 目录与回显
| 方法与路径 | 参数 / 请求体 | 响应要点 |
|---|---|---|
| `GET /api/v1/health` | - | 见 §3 |
| `GET /api/v1/scenarios` | - | `{"ok":true,"scenarios":[{"id","category","name","method","path","protocol","expected_capture","note"}]}`，覆盖全部场景（含 REST/WS/SSE/gRPC/mTLS/反抓包） |
| `ANY /api/v1/echo`（支持 GET/POST/PUT/PATCH/DELETE/OPTIONS） | 任意 query / header / body | `200 {"ok":true,"method","path","raw_query","headers":{...},"query":{...},"body_text","body_base64","body_size","body_sha256","remote_addr","tls":{"enabled":bool,"version":"TLS1.3","proto":"h2|http/1.1","sni":""},"server_time"}`；用于比对叮咚改包/流水线前后字节 |

### 4.2 基础 HTTP(S) 数据形态
| 方法与路径 | 参数 | 响应要点 |
|---|---|---|
| `GET /api/v1/json` | `depth`(默认2,≤5)、`items`(默认5,≤100)、`size`(可选，KB，目标总字节) | 确定性嵌套 JSON `{ok:true, items:[...]}`，含 Unicode 中文、emoji、浮点、布尔、null、长字符串字段 |
| `POST /api/v1/json/echo` | JSON body（≤16 MiB） | `{"ok":true,"keys":n,"canonical":<压缩JSON字符串>,"size":n}`；非法 JSON 返回 400 `{"ok":false,"error":{"code":"INVALID_JSON",...}}` |
| `GET /api/v1/form` | - | 返回简单 HTML 表单（action `/api/v1/form`，POST method，含 text/hidden/checkbox 字段） |
| `POST /api/v1/form` | `application/x-www-form-urlencoded` | `{"ok":true,"form":{"k":["v"]}}` |
| `POST /api/v1/upload` | `multipart/form-data`（字段名任意，多文件） | `{"ok":true,"files":[{"field","filename","size","sha256","content_type"}],"fields":{...}}`；限 32 MiB（`http.MaxBytesReader`） |
| `GET /api/v1/download` | `size`（KB，默认 256，最大 20480）、`type`（`bin`/`text`/`png`，默认 `bin`）、`filename`（可选） | 带 `Content-Disposition: attachment; filename="..."` 与 `X-Content-SHA256`；png 返回合法 PNG 图片头/结构（可用 `image/png` 编码生成纯色图） |

### 4.3 状态码、重定向、Cookie、认证、缓存
| 方法与路径 | 参数 | 响应要点 |
|---|---|---|
| `GET /api/v1/status/{code}` | `{code}` 100–599 | 返回对应状态码 + JSON `{"ok":code<400,"status":code}`（`204`/`304` 无 body） |
| `GET /api/v1/redirect` | `n`(默认1,≤10)、`to`(可选，默认 `/api/v1/health`，仅允许以 `/` 开头的相对路径防开放重定向) | 302 链跳转，最后一跳 `Location: to` |
| `GET /api/v1/cookies/set` | `name`(默认 `dd_session`)、`value`(默认随机 UUID 或时间戳)、`max_age`(秒,可选) | `Set-Cookie` 种下 Cookie（SameSite=Lax, Path=/）并返回 JSON 回显 |
| `GET /api/v1/cookies` | - | 返回请求携带的全部 Cookie JSON |
| `GET /api/v1/auth/basic` | Basic 认证 `admin` / `range123` | 成功 `{"ok":true,"user":"admin","scheme":"basic"}`；失败 401 + `WWW-Authenticate: Basic realm="dd-range"` |
| `GET /api/v1/auth/bearer` | `Authorization: Bearer test-range-token` | 成功 `{"ok":true,"scheme":"bearer"}`；失败 401 |
| `GET /api/v1/auth/apikey` | Header `X-API-Key: range-key-123` 或 query `api_key` | 成功 `{"ok":true,"scheme":"apikey"}`；失败 401 |
| `GET /api/v1/etag` | Header `If-None-Match` | 固定 ETag `"dd-range-v1"`；命中返回 304，否则 200 JSON |

### 4.4 编码、压缩、流式与性能边界
| 方法与路径 | 参数 | 响应要点 |
|---|---|---|
| `GET /api/v1/gzip` | `size`(KB，默认 64) | `Content-Encoding: gzip` 压缩 JSON 响应体 |
| `GET /api/v1/deflate` | `size`(KB，默认 64) | `Content-Encoding: deflate`（zlib 流） |
| `GET /api/v1/chunked` | `chunks`(默认 8,≤100)、`interval_ms`(默认 200,≤2000) | `Transfer-Encoding: chunked`（Go http.Flusher 每段 Flush），每段写一行 JSON `{"seq":i,"ts":...}` 后 Flush |
| `GET /api/v1/large` | `mb`(默认 2，最大 50) | 大体积响应（`application/octet-stream` 确定性字节流或 JSON 填充），带 `Content-Length` |
| `GET /api/v1/slow` | `ms`(默认 3000，最大 30000) | 延迟 `ms` 后返回 JSON `{"ok":true,"elapsed_ms":...}` |
| `GET /api/v1/sse` | `count`(默认 10，0=无限直到客户端断开，最大 10000)、`interval_ms`(默认 500) | `Content-Type: text/event-stream`、`Cache-Control: no-cache`、`Connection: keep-alive`；帧格式 `id: <n>\nevent: tick\ndata: {"seq":n,"ts":"..."}\n\n`，每次 Flush |
| `GET /api/v1/http2` | - | 返回 `{"ok":true,"proto":"HTTP/2.0"|"HTTP/1.1","proto_major":2,"tls":bool,"alpn":...}` |

### 4.5 反抓包与服务端可观测对抗
| 方法与路径 | 参数 | 响应要点 |
|---|---|---|
| `GET /api/v1/anti/proxy-check` | `block`（`1` 表示检测到代理特征时拒绝） | 检查 `Via`、`X-Forwarded-For`、`X-Forwarded-Host`、`X-Forwarded-Proto`、`Forwarded`、`Proxy-Connection`、代理常见自定义头以及请求行形态；返回 `{"ok":true,"proxy_hint":bool,"signals":[...],"remote_addr","tls_proto":...}`；`block=1` 且 `proxy_hint=true` 时返回 **403** `{"ok":false,"error":{"code":"PROXY_DETECTED","signals":[...]}}` |
| `GET /api/v1/anti/ua-check` | - | 校验 `User-Agent` 必须包含 `DDRange/`（否则 **403** `UA_BLOCKED`），用于验证叮咚改包 UA 能力 |
| `GET /api/v1/anti/header-sign` | - | 服务端检查自定义头 `X-Range-Token` 与 `X-Range-Sign`（`Sign = hex(sha256(token + "|dd-salt"))`）；不匹配 403，匹配 200 返回 `{"ok":true,"verified":true}`。用于测试重放/改包时签名失效与流水线重签 |
| `GET /api/v1/anti/mtls-info` | - | 在 mTLS 端口返回 `{"ok":true,"mtls":true,"client_cn":...}`；在非 mTLS 端口返回 `{"ok":true,"mtls":false}` |

## 5. WebSocket 接口（HTTP 端口 `ws://`、HTTPS/mTLS 端口 `wss://`，gorilla/websocket，`CheckOrigin: func(r) bool { return true }`）

| 路径 | 行为 |
|---|---|
| `/ws/echo` | 收到文本帧原样回发文本帧；收到二进制帧原样回发二进制帧；收到 `ping` 自动回 `pong`（gorilla 默认）；回复 JSON 状态查询：若文本为 `{"op":"info"}` 返回连接信息 JSON（remote_addr、子协议、时间） |
| `/ws/chat` | query `room`（默认 `lobby`）、`name`（默认随机）；加入房间广播 `{"type":"join","name":"..."}`，文本消息广播 `{"type":"msg","name":"...","text":"...","ts":...}`，断开广播 `leave`；文本非 JSON 时按纯文本广播 |
| `/ws/heartbeat` | 服务端每 `interval_ms`（query，默认 1000）发送 ping 控制帧，收到 pong 记录 RTT 并通过文本帧发送 `{"type":"pong_rtt","rtt_ms":...}`；同时每 5 秒发一条应用层 JSON 心跳消息 |
| `/ws/subprotocol` | 支持子协议 `dd.proto.v1`、`dd.proto.v2`；若客户端带 `Sec-WebSocket-Protocol`，服务端选择其中一个回传并在握手后首帧发送 JSON `{"selected_subprotocol":"..."}`；客户端不带头时也正常建立连接 |

## 6. gRPC 接口（仅在 HTTPS `:18443` 提供）

proto：`src/server/proto/range.proto`（已生成 `src/server/gen/rangev1/`），package `dd.range.v1`，服务 `dd.range.v1.Range`：
- `Echo(EchoRequest{message, metadata}) -> EchoReply{message, peer, metadata, received_unix_ms}`（原样回显 message，peer 填 `peer.FromContext` 地址，metadata 合并请求 metadata 并附 `server: dingdong-mobile-range`）
- `ServerStream(StreamRequest{count, interval_ms, prefix}) -> stream StreamChunk{seq, payload, timestamp_unix_ms}`（按 interval 推送 count 条，`payload = prefix + "#" + seq`）
- `ClientStream(stream StreamChunk) -> StreamSummary{received, total_bytes}`（统计条数与 payload 字节数）
- `BidiStream(stream StreamChunk) -> stream StreamChunk`（收到一条立即回一条，`payload` 原样或加 `"echo:"` 前缀——统一为**原样回显 payload**、seq 不变）

另实现 `google.golang.org/grpc/health` 标准健康检查服务（状态 SERVING），便于 `grpcurl` 验证。

## 7. H5 页面与静态资源（内嵌进 Go 二进制，`//go:embed`）

- 源文件目录：`src/server/web/`（纯静态 HTML/CSS/原生 JS，无 npm 构建链、无外部 CDN）。
- `GET /` 与 `GET /index.html`：H5 测试面板页面（标题「叮咚移动端靶场 H5」）。
- `GET /assets/app.js`、`GET /assets/style.css`：静态资源（测试带相对路径资源加载、缓存、304）。
- `GET /h5`：重定向到 `/`。
- H5 页面要求：
  - 顶部显示当前页面源（origin）、协议、User-Agent，以及服务端地址输入（默认同源，便于测跨域/改 host）。
  - 按分类列出按钮：基础 HTTP（GET/POST JSON、表单、上传文件、下载二进制、gzip、大响应、慢响应、状态码、重定向、Cookie、Basic/Bearer 认证）、流式与长连接（SSE EventSource 开关、WebSocket echo/chat 连接与发消息、WS 二进制帧发送）、反抓包（proxy-check 带 block=1、UA 检测、签名头、故意用 `fetch` 请求一个**用户可填的跨源地址**测 CORS——服务端对 `/api/v1/*` 默认返回宽松 CORS 头 `Access-Control-Allow-Origin: *` 并支持 OPTIONS 预检，另提供 `GET /api/v1/cors/restricted` 返回 `Access-Control-Allow-Origin: https://allowed.example` 测跨域拦截）。
  - 结果区展示每次请求的状态码、耗时、请求头/响应头摘要、响应体预览，带「清空」按钮。视觉简洁清晰（浅灰底白卡），中文界面。

## 8. 各客户端契约

通用目标：连接靶场服务端跑场景，**并内置多种抓包对抗模式开关**，使用户能用叮咚逐项验证「哪些能抓到、哪些抓不到、为什么」。
所有客户端提供：
- 服务端 Host/IP 与端口配置（HTTP 端口默认 18081，HTTPS 默认 18443，mTLS 默认 18444；模拟器默认 host `10.0.2.2`，真机用户填电脑局域网 IP——客户端 UI 默认 host 设为 `10.0.2.2` 并提示真机修改）。
- **网络/抓包模式开关**（运行时切换或独立按钮触发均可，状态清晰展示）：
  1. `proxy_mode`：遵循系统代理（默认 OkHttp `ProxySelector.getDefault()`） vs **显式直连 NO_PROXY（绕过系统代理）** vs **显式指定代理 host:port**（UI 可填代理 IP 与端口，用于叮咚监听在其他机器/端口的场景）。
  2. `trust_mode`（HTTPS 证书信任策略）：
     - `system`：仅系统默认信任库（装用户 CA 的 Android 7+ 默认不信任用户 CA，除非配 networkSecurityConfig——提供专门 `networkSecurityConfig` 允许用户 CA 的构建变体或资源，见下）。
     - `user_ca`：信任用户安装的 CA + 靶场内置 CA（自定义 TrustManager 同时信任系统/用户 CA 与 `ca.crt`，使装了叮咚 CA 后能抓 HTTPS）。
     - `pin_ca`：**证书绑定**——只信任内嵌 `ca.crt`（忽略系统代理 MITM 证书）→ 叮咚 MITM 默认应抓包失败。
     - `pin_spki`：**公钥哈希绑定**——OkHttp `CertificatePinner` 校验 `pins.txt` 中的 `sha256/...` pin（注意：仅对 `localhost`/配置 host 生效需处理 host 与 SAN 匹配问题：pin 校验规则绑定 `**` 或指定 host 时说明清楚，建议对请求的 host 做 `CertificatePinner.Builder().add(host, pin)` 动态构建）→ 即使信任叮咚 CA 也抓不到。
     - `insecure`：**忽略所有证书错误**（模拟某些 App 的不安全 TrustAll 实现）→ 叮咚 MITM 可直接抓 HTTPS（安全告警展示在 UI 上，仅限靶场测试）。
  3. mTLS 模式：使用内嵌 `client.crt` + `client.key`（PKCS12 或 PEM 解析，Android 建议把 client key/cert 预转为 **PKCS12 `.p12` 或 BKS/PKCS12 keystore 资源文件**放进 `res/raw` 便于加载）访问 `https://host:18444/...`，测试双向 TLS。
  4. cleartext / 明文 HTTP 场景与 HTTP/2（OkHttp 支持 h2 over TLS，HTTP 端口 h2c OkHttp 不支持 prior knowledge 明文 h2 自动升级，文档注明）。

### 8.1 原生 Android 客户端 `src/client-native-android`
- applicationId / namespace：`com.dingdong.range.nativeapp`，应用名「叮咚靶场-原生」。
- Kotlin + OkHttp（`com.squareup.okhttp3:okhttp:4.12.0`）+ `org.jetbrains.kotlinx:kotlinx-coroutines-android`（可选，也可纯线程池 Handler）。minSdk 24，compileSdk 36（或 35），targetSdk 35。
- Gradle：AGP `9.1.0`，Kotlin `2.4.0`，wrapper 已预置（gradle-9.3.1-all）；`gradle.properties` 需含 `android.useAndroidX=true`、`android.newDsl=false`、`android.builtInKotlin=false`、`org.gradle.java.home=/usr/lib/jvm/java-21-openjdk-amd64`；仓库配置阿里云镜像优先（参照主仓 settings.gradle.kts）。使用传统 View 体系（AppCompat 或原生 Activity 纯代码布局均可，**不引入 Compose** 以保持轻量与零额外插件风险）。
- UI 要求：顶部服务器配置（host、httpPort、httpsPort、代理模式切换、代理地址输入、证书信任策略切换），中部按分组排列场景按钮（可滚动），底部结果显示区（状态码/耗时/协议/响应头/响应体，支持清空与长按复制）。
- 需要内置资源：`res/raw/ca.crt`（从 `src/shared/certs/ca.crt` 复制，注意 Android `res/raw` 文件名小写下划线）以及 keystore（mTLS PKCS12）。客户端源码内嵌 CA 证书 PEM 常量或读取 `res/raw/ca.crt` 均可，但**源码里同时写死一份 PEM 常量更稳妥（防止 res/raw 编码问题）**——推荐代码常量 + pins 常量（pin 字符串见 `src/shared/certs/pins.txt`）。
- `networkSecurityConfig`：默认 `src/main/res/xml/network_security_config.xml` 配置 `cleartextTrafficPermitted="true"`（允许 HTTP 明文测试），并提供一个 productFlavor 或 manifestPlaceholder 切换「允许用户 CA」与「仅系统 CA」？为简单可验收：**主 manifest 默认不信任用户 CA（Android 7+ 默认行为，targetSdk≥24 天然如此，不额外加 `<certificates src="user"/>`）**，而 `user_ca` 模式由代码里的自定义 TrustManager 显式信任系统+用户 CA（用 AndroidCAStore 或加载系统信任的 `KeyStore.getInstance("AndroidCAStore")`）。清晰区分 `system` 与 `user_ca`。
- iOS 预留：本目录不做 iOS；iOS 目录由另一代理在 `src/client-native-ios` 维护。

### 8.2 H5 套壳客户端 `src/client-webview-android`
- applicationId / namespace：`com.dingdong.range.webview`，应用名「叮咚靶场-WebView」。纯 WebView 加载服务端 H5 页面（`http://<host>:18081/` 或 `https://<host>:18443/`），界面以 WebView 为主。
- 顶部紧凑原生工具条：URL/host 配置 + 「加载 HTTP」「加载 HTTPS」按钮 + 三个开关（Switch/CheckBox）：
  1. **允许 SSL 错误**（`WebViewClient.onReceivedSslError` 中 `handler.proceed()`）——默认 **关闭**（默认 `handler.cancel()`，模拟正规 App 遇到 MITM 证书拦截的表现）；打开后模拟忽略证书错误。
  2. **允许混合内容**（`settings.mixedContentMode = MIXED_CONTENT_ALWAYS_ALLOW`，对应 Switch，默认关闭=COMPATIBILITY 或 NEVER）。
  3. **WebView 走系统代理开关说明**：Android WebView 代理由系统 `http_proxy` / Wi-Fi 代理控制，App 内不直接改（提供按钮调用 `WebView.setWebContentsDebuggingEnabled(true)` 始终开启调试便于对比）；另加一个「用原生 OkHttp 发一次请求」对比按钮，展示同设备上 OkHttp 与 WebView 走代理差异。
- 权限：`INTERNET`、`ACCESS_NETWORK_STATE`；manifest `usesCleartextTraffic="true"`；`domStorageEnabled=true`、`javaScriptEnabled=true`。

### 8.3 iOS 原生预留骨架 `src/client-native-ios`
- 目录结构：`Package.swift`（Swift Package，`DDRangeCore` library target + `DDRangeCoreTests` test target，放在子路径避免顶层结构干扰）或直接 `Sources/DDRangeCore/*.swift` + `Tests/DDRangeCoreTests/*.swift`（放 `src/client-native-ios/` 下，标准 SPM 布局）+ `README.md`（说明 iOS 后续实现路线与 Xcode 工程接入方式）+ `App/`（预留 UIKit/SwiftUI 入口占位文件 `RangeApp.swift` 与接口协议）。
- Swift 接口协议定义（**可编译的 Swift Package**，即使本机无 macOS 无法 swift build 也要保证语法严谨、不依赖非公开 API）：
  - `ScenarioClient` protocol：`func fetchEcho(...) async throws -> EchoResult`、`func setProxyPolicy(...) `、`func setTrustPolicy(...) ` 等。
  - 枚举与类型：`ProxyPolicy`（`.system`、`.direct`、`.custom(host: String, port: Int)`）、`TrustPolicy`（`.system`、`.pinnedCA`、`.pinnedSPKI(String)`、`.insecure`）对应 Foundation `URLSessionConfiguration` 的 `connectionProxyDictionary` 与 `URLSessionDelegate.urlSession(_:didReceive:completionHandler:)` 挑战处理骨架（含 `SecTrustSetAnchorCertificates` / `SecTrustEvaluateWithError` 注释清晰的实现或安全占位）。
  - 纯 Foundation + Security framework，避免第三方依赖。

### 8.4 Flutter 客户端 `src/client-flutter`
- 用 `flutter create --org com.dingdong.range --project-name dd_mobile_range --platforms=android,ios .` 生成（含 Android 与 iOS 目录，天然带 iOS 工程骨架）。应用显示名「叮咚靶场-Flutter」。
- 依赖：`http`（或纯 `dart:io` `HttpClient`——推荐核心用 `dart:io HttpClient` 因为它直接支持 `findProxy`、`SecurityContext`、`badCertificateCallback`，能精确测代理绕过/证书绑定/自定义 CA 行为！WebSocket 用 `dart:io WebSocket` 或 `web_socket_channel`）。尽量少依赖（只 `http` 可选，甚至零第三方运行时依赖纯 `dart:io` + Flutter SDK 更稳）。
- 功能同 §8 通用要求：host/port 配置、代理策略（`findProxy` 返回 `DIRECT` 绕过系统代理 vs `PROXY host:port` vs 系统默认——注明 Dart `HttpClient` 默认不读 Android Wi-Fi 代理，是典型抓不到场景！）、证书信任策略（`SecurityContext` 加载内嵌 CA PEM 只信该 CA = `pin_ca`；`badCertificateCallback` 返回 true = `insecure`；默认空 `SecurityContext` + 系统信任 = `system`；`user_ca` 在 dart:io 用默认 `SecurityContext` 系统/用户行为说明）、WS echo 收发（文本+二进制）、SSE 流式读取（`HttpClient` 流式逐行监听 `data:`）、上传/下载/大响应/慢响应/gzip（`dart:io` 自动解压说明）/状态码/重定向/认证。
- 内嵌 `ca.crt` PEM 常量、`client.p12` 放 `assets/`（mTLS `SecurityContext` `useCertificateChainBytes` / `usePrivateKeyBytes` 支持 PEM 形式——dart:io 可直接用 `client.crt`/`client.key` PEM 字符串常量，比 p12 简单！客户端 key/cert 用源码 PEM 常量）。
- Android manifest 加 `INTERNET` 权限与 `android:usesCleartextTraffic="true"`（含 debug/profile）。
- `flutter analyze` 零 issue；写 `test/widget_test.dart` 基础 widget 测试并通过 `flutter test`。

## 9. 测试与质量硬约束

1. 单文件 ≤ 500 行（生成代码 `.pb.go`、`.gradle` wrapper 与锁文件除外；Dart 生成文件除外）。
2. 临时文件、构建中间产物、日志统一放仓库根 `tmp/`（绝对路径），不散落根目录。APK 构建产物复制到 `tmp/build/` 便于用户取用。
3. 提交前自验：
   - Go 服务端：`go vet ./...`、`go test ./...`、交叉编译（linux/amd64）通过；`go mod vendor` 生成 `vendor/` 并纳入 git（用户要求允许第三方 + vendor）。
   - Android 两端：`:app:assembleDebug` 构建成功，APK 复制到 `tmp/build/`（APK 本身不入 git）。
   - Flutter：`flutter analyze` + `flutter test` + `flutter build apk --debug` 成功并复制到 `tmp/build/`。
   - iOS 骨架：不要求本机编译，目录与 Swift 接口完整。

## 10. AI 代理 CLI 控制面（v1）

业务端点（`/api/v1/*`、`/ws/*`、gRPC、H5 页面）保持不变；控制面独立挂载于 `/cli/v1/*`，供 AI 代理与本地 CLI 子命令调用。

### 10.1 构建档位与默认开关

- `src/server/internal/buildinfo/buildinfo.go`：`var Mode = "dev"`，`IsProd()` 判断 `Mode == "prod"`；`profile` 字段返回 `"dev"` 或 `"prod"`。
- 默认启用：`enabled` 缺省值 = `!IsProd()`，即开发构建默认开启、生产构建默认关闭。
- 生产注入：`scripts/build-server.sh` 与 `.github/workflows/release.yml` 的 `go build` 使用 `-ldflags "… -X dingdong-mobile-range/server/internal/buildinfo.Mode=prod"`；`scripts/dev.sh` / `go run` 保持 `dev`。
- 生产构建可显式开启：`-cli on` / `DINGDONG_CLI=1` / 配置文件 `enabled: true`。

### 10.2 配置与优先级

- 优先级：**启动参数 > 环境变量 > 配置文件 > 构建默认**。
- YAML 配置文件（camelCase）：

```yaml
version: 1
enabled: true        # 缺省按构建环境（dev=true / prod=false）
remoteEnabled: false
remoteToken: ""
```

- 路径解析：`-cli-config` > 环境变量 `DINGDONG_CLI_CONFIG` > 默认 `<os.UserConfigDir()>/dingdong/mobile-range/cli.yaml`；文件不存在时使用默认值，不要求自动创建。
- 启动参数：
  - `-cli auto|on|off`（`auto` 按构建默认；非法值报错 exit 2）
  - `-cli-config <path>`
  - `-cli-token <token>`
  - `-cli-token-file <path>`（读取并去首尾空白）
  - `-cli-remote`（Go bool flag，支持 `-cli-remote` / `-cli-remote=false`；仅显式出现时覆盖配置文件/环境变量）
- 环境变量：
  - `DINGDONG_CLI`：`1`/`0`/`true`/`false`/`on`/`off`（大小写不敏感）
  - `DINGDONG_CLI_REMOTE`：`1`/`0`
  - `DINGDONG_CLI_TOKEN`
  - `DINGDONG_CLI_CONFIG`
- 校验：
  - 生效的 `remoteEnabled == true` 且 `token` 去空白后长度 `< 16` → stderr 报错，进程退出码 2；
  - 显式 `-cli-remote`（为 true）但无有效 token → 同样 stderr 报错 exit 2；
  - `remoteEnabled == false` 时忽略 token（不校验长度、不用于鉴权）。
- token 生成：32 字节随机数经 base64url 无填充编码（43 字符）。

### 10.3 访问策略（`/cli/v1/*`）

按以下顺序执行，拒绝也写审计日志：

1. `enabled == false` → `403` JSON：
   `{"ok":false,"error":{"code":"cli_disabled","message":"CLI 控制面未启用（生产默认关闭；可用 -cli on 或 DINGDONG_CLI=1 显式开启）"}}`
2. 请求带任意非空 `Origin` 头 → `403` `code=origin_forbidden`；`/cli/v1/*` **不经过** `/api/v1/*` 的 CORS 中间件，任何 `/cli/v1/*` 响应（含拒绝、成功、错误）都不携带 `Access-Control-Allow-Origin`。
3. 仅用 `r.RemoteAddr` 判定对端是否回环（`net.SplitHostPort` + `net.ParseIP(host).IsLoopback()`），不看 `X-Forwarded-For`。回环（`127.0.0.1`/`::1`）免 token 通过。
4. 非回环：要求 `remoteEnabled == true` 且 token 去空白长度 ≥ 16：
   - 未开启远程访问（或 token 无效）→ `403` `code=forbidden`；
   - 缺少/空 `Authorization` → `401` `{"ok":false,"error":{"code":"unauthorized","message":"..."}}`；
   - `Authorization: Bearer <token>` 与配置 token 用 `crypto/subtle.ConstantTimeCompare` 比较，不匹配 → `403` `code=forbidden`。
   - **注意**：`-host` 默认 `0.0.0.0`，因此局域网访问与 Android 模拟器 `10.0.2.2` 都是非回环来源，必须配置 `remoteEnabled` + token；本机 `127.0.0.1` 回环免 token。
5. 审计日志：每次控制面调用（含拒绝）通过 `log.Printf` 输出结构化键值：
   `cli_audit command=<cmd> source=local|<remoteIP> ok=<true|false> errorCode=<code|-> durationMs=<n>`；
   绝不记录 args/body/token。

### 10.4 端点与命令

- `GET /cli/v1/status` → `200`：
  `{"ok":true,"result":{"name":"dingdong-mobile-range","version":"0.1.0","profile":"dev|prod","cliEnabled":true,"commands":["status","health","scenarios","records","records_reset"]}}`
- `POST /cli/v1/invoke`：
  - 请求体：`{"command":"<name>","args":{...}}`，`args` 省略/null 视为 `{}`。
  - 成功：`200 {"ok":true,"result":...}`。
  - 未知命令：`404 {"ok":false,"error":{"code":"unknown_command","message":"..."}}`。
  - 参数/执行错误：`400 {"ok":false,"error":{"code":"bad_request","message":"..."}}` 或 `422 {"ok":false,"error":{"code":"command_failed","message":"..."}}`。
  - 命令集：
    - `status`：与 `GET /cli/v1/status` 的 `result` 相同。
    - `health`：复用 `GET /api/v1/health` 逻辑，`result` 为同结构 `{"ok":true,"service":"dingdong-mobile-range","version":"0.1.0","time":"<RFC3339>"}`。
    - `scenarios`：复用 `GET /api/v1/scenarios` 目录，`result` 为 `{"ok":true,"scenarios":[...]}`（与业务目录一致）。
    - `records`：可选 `args.limit`（非负整数，取最近 N 条）；`result` 为 `{"count":<返回条数>,"total":<环内条数>,"capacity":200,"records":[{method,path,status,durationMs,timestamp},...]}`。
    - `records_reset`：清空记录环，`result` 为 `{"cleared":<清空条数>,"count":0}`。
- 内存请求记录环：容量 200，中间件记录非 `/cli/*` 的 HTTP 业务请求摘要 `{method,path,status,durationMs,timestamp}`（不记请求体/敏感头）；`/cli/*` 调用本身不进入记录环。

### 10.5 同二进制 CLI 客户端

- 入口：`src/server/cmd/server/main.go` 在 `flag.Parse()` 前检测 `os.Args[1]`；若为下列已知子命令则进入 CLI 客户端模式并退出，不启动服务端；否则照旧解析服务端 flags 并启动。
- 子命令：
  - `doctor`：发现（`/api/v1/health` 服务名）、连通、鉴权（`/cli/v1/status`）、版本一致性自检。
  - `info`：汇总 `status` + `health` + `scenarios`（`scenarios` 为 `{count,categories,ids}` 摘要）。
  - `status`：`GET /cli/v1/status`。
  - `scenarios`：调用 `invoke scenarios`。
  - `records [--limit n]`：调用 `invoke records`。
  - `records_reset`：调用 `invoke records_reset`。
  - `request <METHOD> <path> [--json '<json>'|--data '<raw>'|--data @file]`：直接对靶场业务路径发 HTTP 请求联调（不携带 CLI token；`--json` 校验合法 JSON 并设 `Content-Type: application/json`；`--data @-` 读 stdin）。
  - `invoke <command> [--args '<json>'|--args @file|-]`：调用 `POST /cli/v1/invoke`；stdin `-` 读取 JSON 对象。
  - `token`：离线生成 32 字节随机 token（base64url 无填充），输出 `{"ok":true,"token":"..."}`。
  - `help`：输出 JSON 帮助（子命令、全局参数、环境变量、示例）。
- 全局参数：`--endpoint/-e`、`--token`、`--token-file`、`--pretty`、`--timeout-ms`（默认 `15000`）、`--ca <pem>`、`--insecure`、`--client-cert <pem>`、`--client-key <pem>`（mTLS）。Go flag 单/双横线均可；支持参数与位置参数交错。
- 环境变量：`DINGDONG_CLI_ENDPOINT`、`DINGDONG_CLI_TOKEN`、`DINGDONG_CLI_TOKEN_FILE`；默认 endpoint 为 `http://127.0.0.1:18081`。优先级：命令行 > 环境变量 > 默认。
- token 解析优先级：`--token` > `--token-file` > `DINGDONG_CLI_TOKEN` > `DINGDONG_CLI_TOKEN_FILE`；仅对 `/cli/v1/*` 请求附加 `Authorization: Bearer <token>`，不写入日志、URL、输出，也不发送给 `/api/v1/*` 业务请求。
- 输出与退出码：
  - 成功：stdout 单个 JSON（默认紧凑，`--pretty` 缩进 2 空格）；失败：stderr `{"ok":false,"error":{"code":"...","message":"..."}}`。
  - 退出码：`0` 成功；`1` 服务端或命令错误（含 `command_failed`、5xx、版本不一致）；`2` 参数错误或未知命令（含服务端 `bad_request` / `unknown_command`）；`3` 鉴权或远程拒绝（`unauthorized` / `forbidden` / `origin_forbidden` / `cli_disabled`）；`4` 连接、发现或超时（`connection_failed` / `timeout`）。
- 示例：

```bash
range-server status --endpoint http://127.0.0.1:18081
range-server doctor --endpoint https://127.0.0.1:18443 --ca src/shared/certs/ca.crt
range-server status --endpoint https://127.0.0.1:18444 \
  --ca src/shared/certs/ca.crt --client-cert src/shared/certs/client.crt --client-key src/shared/certs/client.key
range-server info
range-server invoke health
range-server records --limit 20
range-server records_reset
range-server request GET /api/v1/health
range-server request POST /api/v1/echo --json '{"hello":"dd"}'
range-server token
# 远程（局域网 / 10.0.2.2）：
range-server -host 0.0.0.0 -cli-remote -cli-token <remote-token>
range-server status --endpoint http://192.168.1.10:18081 --token <remote-token>
```
