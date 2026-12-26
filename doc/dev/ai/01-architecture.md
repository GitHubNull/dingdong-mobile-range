# 架构速览（面向 AI 代理）

## 模块边界与调用关系

```
src/server/                         # Go module: dingdong-mobile-range/server
  cmd/server/                       # 二进制入口：flag 解析、证书加载、三监听器启动与优雅关闭
  cmd/certgen/                      # 证书生成器（ca/server/client 证书、ca/server/client 私钥、SPKI pin）
  gen/rangev1/                      # protoc 生成代码（package rangev1，勿手改）
  proto/range.proto                 # gRPC 定义（dd.range.v1.Range，4 方法）
  vendor/                           # 已 vendor 的 Go 依赖（提交进 git）
  web/                              # 纯 HTML/CSS/JS H5 面板（go:embed 内嵌，无 npm）
  <业务包目录>/                      # 具体分包以代码为准（避免 internal 私有包依赖外部测试）

src/client-native-android/          # 独立 Gradle 工程（AGP 9.1.0 / Kotlin 2.4.0 / OkHttp 4.12）
  app/src/main/res/raw/client.p12    # mTLS PKCS12（密码 range123）
  # Kotlin 常量内置 ca.crt PEM 与 SPKI pin

src/client-webview-android/         # 独立 Gradle 工程，WebView 加载 :18081 或 :18443 的 H5
src/client-flutter/                 # Flutter 工程（flutter create --org com.dingdong.range --project-name dd_mobile_range）
  lib/certs.dart                    # caPem、clientCertPem、clientKeyPem 内嵌常量
  lib/sha256.dart                   # 纯 Dart SHA-256（避免引第三方包）
src/client-native-ios/              # SPM Package DDRangeCore（URLSession + SecTrust 接口骨架）+ App/ 占位
src/shared/certs/                   # 测试 CA、服务端证书/私钥、客户端证书/私钥、client.p12、pins.txt
```

## 三端口与分流规则（速记）

- `:18081`：`h2c` 包装的 mux → HTTP/1.1 REST + WebSocket + H5；支持 h2c prior-knowledge。
- `:18443`：TLS（`ca.crt` 签发的 `server.crt`，SAN 含 `localhost`、`127.0.0.1`、`::1` 及本机活跃网卡 IPv4），ALPN `["h2","http/1.1"]`。`ProtoMajor==2 && Content-Type` 以 `application/grpc` 开头 → `grpc.Server.ServeHTTP`，其余 → mux。WS 走 wss。
- `:18444`：与 `:18443` 相同 mux，但 TLS `ClientAuth=RequireAndVerifyClientCert`（ClientCAs 为 `ca.crt`）。

## 测试依赖方式

`test/` 是独立 module（`dingdong-mobile-range/test`），`replace dingdong-mobile-range/server => ../src/server` 仅用于引用公开包 `gen/rangev1`。
黑盒测试通过 `exec.Command(RANGE_SERVER_BIN, "-host","127.0.0.1","-http-port",...,"-https-port",...,"-mtls-port",...,"-cert-dir",...)` 启动服务端，动态 `net.Listen(":0")` 拿空闲端口，轮询 `/api/v1/health` 最多 10s 就绪，`m.Run()` 结束后 `Process.Kill()` + `Wait()`。
