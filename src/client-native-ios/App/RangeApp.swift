// 预留 SwiftUI App 入口草案。
// 本文件不在 SPM target 路径内；拷入 Xcode App target 时请确保工程内只有一个 @main 入口。
#if canImport(SwiftUI)
import Foundation
import SwiftUI
import DDRangeCore

@main
struct RangeApp: App {
    var body: some Scene {
        WindowGroup {
            RangeRootView()
        }
    }
}

struct RangeRootView: View {
    @State private var host = "10.0.2.2"
    @State private var httpPort = "18081"
    @State private var httpsPort = "18443"
    @State private var useHTTPS = false
    @State private var proxyMode = 0 // 0 system, 1 direct, 2 custom
    @State private var proxyHost = "10.0.2.2"
    @State private var proxyPort = "8080"
    @State private var trustMode = 0 // 0 system, 1 pinnedCA, 2 pinnedSPKI, 3 insecure
    @State private var output = "尚未请求\n提示：真机请把 Host 改为电脑局域网 IP"
    @State private var busy = false

    var body: some View {
        NavigationView {
            Form {
                Section(header: Text("靶场连接")) {
                    TextField("Host / IP", text: $host)
                        .keyboardType(.URL)
                        .autocapitalization(.none)
                    TextField("HTTP 端口", text: $httpPort)
                        .keyboardType(.numberPad)
                    TextField("HTTPS 端口", text: $httpsPort)
                        .keyboardType(.numberPad)
                    Toggle("使用 HTTPS 请求 echo", isOn: $useHTTPS)
                }
                Section(header: Text("代理策略（抓包对照）")) {
                    Picker("代理模式", selection: $proxyMode) {
                        Text("系统代理").tag(0)
                        Text("直连 NO_PROXY").tag(1)
                        Text("指定代理").tag(2)
                    }
                    if proxyMode == 2 {
                        TextField("代理 IP", text: $proxyHost)
                            .autocapitalization(.none)
                        TextField("代理端口", text: $proxyPort)
                            .keyboardType(.numberPad)
                    }
                }
                Section(header: Text("证书信任策略")) {
                    Picker("信任策略", selection: $trustMode) {
                        Text("系统默认").tag(0)
                        Text("绑定内嵌 CA").tag(1)
                        Text("绑定服务端 SPKI").tag(2)
                        Text("忽略证书错误 insecure").tag(3)
                    }
                    if trustMode == 3 {
                        Text("安全警告：忽略所有证书错误，仅限靶场测试，叮咚 MITM 可直接抓包。")
                            .font(.footnote)
                            .foregroundColor(.red)
                    }
                }
                Section {
                    Button(action: runScenario) {
                        HStack {
                            Text(busy ? "请求中…" : "发送 /api/v1/echo")
                            if busy { Spacer(); ProgressView() }
                        }
                    }
                    .disabled(busy)
                }
                Section(header: Text("结果")) {
                    Text(output)
                        .font(.system(.footnote, design: .monospaced))
                        .textSelection(.enabled)
                }
            }
            .navigationTitle("叮咚靶场-原生(iOS)")
        }
    }

    private func runScenario() {
        guard let http = Int(httpPort), let https = Int(httpsPort) else {
            output = "端口格式错误"
            return
        }
        let config = RangeConfig(host: host, httpPort: http, httpsPort: https)
        let proxy: ProxyPolicy
        switch proxyMode {
        case 1:
            proxy = .direct
        case 2:
            proxy = .custom(host: proxyHost, port: Int(proxyPort) ?? 8080)
        default:
            proxy = .system
        }
        let trust: TrustPolicy
        switch trustMode {
        case 1:
            trust = .pinnedCA
        case 2:
            trust = .pinnedSPKI(EmbeddedCertificates.serverSPKIPin)
        case 3:
            trust = .insecure
        default:
            trust = .system
        }
        let endpoint: RangeEndpoint = useHTTPS ? .https : .http
        busy = true
        output = "请求中…"
        Task {
            let client = URLSessionScenarioClient(config: config, proxyPolicy: proxy, trustPolicy: trust)
            do {
                let result = try await client.fetchEcho(
                    path: "/api/v1/echo",
                    query: ["from": "ios-native-swiftui"],
                    endpoint: endpoint
                )
                output = """
                状态码: \(result.statusCode)
                耗时: \(result.elapsedMilliseconds) ms
                URL: \(result.url)

                \(String(result.bodyText.prefix(2000)))
                """
            } catch {
                output = "请求失败：\(error.localizedDescription)\n\(String(describing: error))"
            }
            busy = false
        }
    }
}
#endif
