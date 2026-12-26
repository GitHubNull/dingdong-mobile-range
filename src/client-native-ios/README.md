# 叮咚靶场 iOS 原生客户端预留骨架（DDRangeCore）

本目录是叮咚移动端靶场 **iOS 原生客户端的预留骨架**，提供纯 Swift Package（SwiftPM）形式的网络与证书信任核心 `DDRangeCore`，以及 `App/` 下预留的 SwiftUI 入口草案。

## 1. 定位与为何预留

- **定位**：按 `doc/dev/ai/contracts.md` §8.3 固化 iOS 原生客户端的核心协议、代理策略、证书信任策略与 WebSocket 接口。未来在 macOS/Xcode 上实现 SwiftUI/UIKit 界面时，直接复用此 Package，不重写网络层。
- **为何不在当前仓库 CI/Linux 上直接生成 Xcode App 工程**：当前开发机为 Linux，没有 Xcode、Apple SDK 与代码签名环境，无法验证 `.xcodeproj` 工程文件、`build settings` 与真机/模拟器行为。与其提交无法编译验证的工程文件，不如交付标准、可读、API 严谨且带单元测试的 SPM 核心包。Xcode 工程文件一旦在 macOS 上生成后通常由 Xcode 维护更可靠。

## 2. 目录结构

```text
Package.swift                                  # swift-tools-version:5.9，platforms iOS 15 / macOS 12
Sources/DDRangeCore/
  Models.swift                                 # ProxyPolicy / TrustPolicy / RangeConfig / EchoResult / ScenarioError / 内嵌 CA 与 pin
  ScenarioClient.swift                         # ScenarioClient 协议与默认参数扩展
  URLSessionScenarioClient.swift               # URLSession + connectionProxyDictionary + SecTrust 信任挑战实现
  WebSocketClient.swift                        # URLSessionWebSocketTask 封装
Tests/DDRangeCoreTests/
  DDRangeCoreTests.swift                       # XCTest（代理字典、URL 生成、Codable、内嵌证书解析，无需真网络）
App/
  README.md                                    # App 层工程放置说明
  RangeApp.swift                               # SwiftUI 入口草案（#if canImport(SwiftUI) 包裹）
```

## 3. 在 macOS 上打开或嵌入 App 工程

### 方式 A：直接用 Xcode 打开 Package 调试核心库

1. 安装 Xcode 15+（Package 声明最低 Swift tools 5.9，推荐与主仓工具链匹配的新版本）。
2. 用 Finder 双击 `Package.swift`，或执行：
   ```bash
   xed /path/to/dingdong-mobile-range/src/client-native-ios/Package.swift
   ```
   或命令行打开目录：`open -a Xcode src/client-native-ios`。
3. 在 Xcode 顶部 scheme 选择器中选择 `DDRangeCore`（或 `DDRangeCore-Package`）与任一 iOS Simulator / Mac 目标。
4. `Cmd + U` 运行 `DDRangeCoreTests`。测试只验证纯本地逻辑与内嵌 CA 解析，不需要服务端在线。
5. 若接真机调试，先在电脑上启动服务端：`src/server/cmd/server`（默认监听 `0.0.0.0:18081` / `:18443` / `:18444`），UI 中把 `host` 改为电脑的局域网 IPv4。模拟器在电脑上运行时也可填 `127.0.0.1`。

### 方式 B：作为本地 Package 嵌入 iOS App 工程（推荐）

1. 在 Xcode 中 `File > New > Project... > iOS > App` 新建 App（建议 interface 选 SwiftUI，deployment target iOS 15+）。工程文件建议放在 `src/client-native-ios/App/` 下（注意避免把 `App/` 本身作为 SPM target 路径；`Package.swift` 已显式限定 `Sources/DDRangeCore` 与 `Tests/DDRangeCoreTests`，所以放 `App/` 不会污染 SPM 编译）。
2. Xcode 菜单 `File > Add Package Dependencies... > Add Local...`，选择 `src/client-native-ios/` 目录（即本 `Package.swift` 所在目录）。
3. 将 library product `DDRangeCore` 链接到 App target。
4. 把本目录 `App/RangeApp.swift` 中的 `RangeApp`、`RangeRootView` 和 `RangeViewModel` 内容复制/合并进 Xcode 新建 App 生成的入口文件（Xcode 模板已生成一个 `@main struct xxxApp`，注意一个 App target 只能有一个 `@main` 入口）。

## 4. 后续 UI 开发步骤建议

1. **连接配置区**：Host（模拟器默认 `127.0.0.1`，真机填电脑局域网 IP；默认常量 `10.0.2.2` 来自跨端契约提示）、HTTP `18081`、HTTPS `18443`、mTLS `18444` 端口编辑与持久化（`UserDefaults`）。
2. **代理策略控件**：映射 `ProxyPolicy.system`（`connectionProxyDictionary = nil`，遵循系统 Wi-Fi 代理）/ `.direct`（显式关闭代理，抓包绕过对照）/ `.custom(host, port)`（指向叮咚监听地址）。改策略调用 `ScenarioClient.setProxyPolicy`，对后续新建任务生效。
3. **证书信任控件**：映射 `TrustPolicy.system` / `.pinnedCA` / `.pinnedSPKI(pin)` / `.insecure`。把当前模式大字展示在结果区顶部，避免误判抓包结果。
4. **场景面板**：按契约 §4–§6 分组列出 REST、SSE（`URLSession.bytes(for:)` 按行读取）、WebSocket（echo/chat/heartbeat/subprotocol，调用 `openWebSocket` 后 `startReceiveLoop`）。mTLS 双向认证还需在 URLSession 中处理 `NSURLAuthenticationMethodClientCertificate` 挑战（`SecPKCS12Import` 导入 `client.p12` 构造 `SecIdentity` 与 `URLCredential`），当前骨架预留 `RangeConfig.mtlsPort` 与 `.clientCertificate` 默认回调分支，后续补充即可。
5. **结果区**：展示 `EchoResult.statusCode`、`elapsedMilliseconds`、响应头与 `bodyText`；非 2xx 也作为正常结果展示，只有网络/TLS 错误进入 `catch`。
6. **ATS（App Transport Security）与明文 HTTP**：
   - iOS 默认 ATS 限制明文 HTTP 与部分 IP 直连。真机/模拟器访问 `http://<IP>:18081` 若被系统策略提前拦截（错误常为 `NSURLErrorAppTransportSecurityRequiresSecureConnection`，甚至不触发 `serverTrust` 挑战），需在宿主 App 的 `Info.plist` 添加测试用 `NSAppTransportSecurity` 配置：
     - 仅靶场调试建议精确放行对应 IP 的 `NSExceptionDomains`（`NSExceptionAllowsInsecureHTTPLoads = true`），或在内部调试构建短期开启 `NSAllowsArbitraryLoads = true`。
     - **注意**：`NSAllowsArbitraryLoads` 上线到 App Store 会触发审核说明，靶场 App 不应上架分发。
   - 自定义 `TrustPolicy` 处理的是 HTTPS 证书链校验；ATS 的协议版本/明文限制在 TLS 信任挑战之前生效，两者要分开排查。

## 5. 证书绑定与代理抓包说明

- **内嵌 CA 常量**：`EmbeddedCertificates.rootCAPEM` 已内嵌当前 `src/shared/certs/ca.crt` 的真实 PEM，同时注明由构建脚本同步 `src/shared/certs/ca.crt`（运行时不读仓库文件路径，因为 iOS 沙盒无法访问宿主机源码目录）。
- **SPKI pin**：`EmbeddedCertificates.serverSPKIPin` 同步自 `src/shared/certs/pins.txt`（`sha256/<base64>`）。代码从证书 DER 中精确截取 `SubjectPublicKeyInfo` 原始编码计算 SHA-256，同时兼容对 `SecKeyCopyExternalRepresentation` 原始公钥字节哈希的 pin 格式。
- **证书重生成必须同步**：执行 `scripts/gen-certs.sh` 会更换 CA、server 证书与 SPKI pin。改证书后若不更新 `Models.swift` 中的常量，`pinnedCA` / `pinnedSPKI` 对服务端都会**按设计失败**（这正是 pinning 测试想要观察的现象，但常规功能测试时要记得同步）。
- **各信任模式预期抓包表现**：
  - `system`：系统信任库。仅当叮咚 CA 被信任时才可能抓到（注意 iOS 安装描述文件后还要在「设置 → 通用 → 关于本机 → 证书信任设置」手动开启完全信任）。
  - `pinnedCA`：只锚定内嵌靶场 CA。叮咚 MITM 替换证书后链根变成叮咚 CA，应握手失败。
  - `pinnedSPKI`：只认指定 SPKI 哈希。即使叮咚 CA 完全受系统信任，MITM 叶证书公钥不同也失败。
  - `insecure`：返回 `URLCredential(trust: serverTrust)` 且 disposition 为 `.useCredential`，忽略证书错误，叮咚 MITM 通常可抓 HTTPS（域名不匹配同样忽略）。仅用于靶场。
- **代理路径差异**：iOS 上系统代理通常由 Wi-Fi 设置或受管配置/VPN 决定；`ProxyPolicy.custom` 通过 `URLSessionConfiguration.connectionProxyDictionary` 显式指定代理，适合把流量指向叮咚在其他机器/非标准端口上的监听。
- **安全边界**：仅面向已获授权的测试目标。`.insecure` 与明文 ATS 例外严禁用于生产业务。
