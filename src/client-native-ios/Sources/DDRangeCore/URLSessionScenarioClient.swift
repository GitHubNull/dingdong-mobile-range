import CryptoKit
import Foundation
import Security
#if canImport(CFNetwork)
import CFNetwork
#endif
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif

internal enum ProxyConfigurationBuilder {
    /// 生成 URLSessionConfiguration.connectionProxyDictionary 对应的字典。
    static func dictionary(for policy: ProxyPolicy) -> [AnyHashable: Any]? {
        #if canImport(CFNetwork)
        let httpEnable = kCFNetworkProxiesHTTPEnable as String
        let httpProxy = kCFNetworkProxiesHTTPProxy as String
        let httpPort = kCFNetworkProxiesHTTPPort as String
        let httpsEnable = kCFNetworkProxiesHTTPSEnable as String
        let httpsProxy = kCFNetworkProxiesHTTPSProxy as String
        let httpsPort = kCFNetworkProxiesHTTPSPort as String
        #else
        let httpEnable = "HTTPEnable"
        let httpProxy = "HTTPProxy"
        let httpPort = "HTTPPort"
        let httpsEnable = "HTTPSEnable"
        let httpsProxy = "HTTPSProxy"
        let httpsPort = "HTTPSPort"
        #endif

        switch policy {
        case .system:
            // nil 表示不覆盖 URLSession 默认代理，抓包点：系统 Wi-Fi 代理 / VPN / http_proxy 行为。
            return nil
        case .direct:
            // 抓包点：显式关闭代理，即使 Wi-Fi 配了 HTTP 代理，此处也应直连目标。
            return [
                httpEnable: 0,
                httpsEnable: 0
            ] as [AnyHashable: Any]
        case .custom(let host, let port):
            // 抓包点：同时设置 HTTP 代理与 HTTPS CONNECT 代理，确保 HTTP/HTTPS 都指向指定代理。
            return [
                httpEnable: 1,
                httpProxy: host,
                httpPort: port,
                httpsEnable: 1,
                httpsProxy: host,
                httpsPort: port
            ] as [AnyHashable: Any]
        }
    }
}

/// 基于 URLSession 的可编译实现。纯 Foundation + Security + CryptoKit，无第三方依赖。
public final class URLSessionScenarioClient: ScenarioClient {
    public let config: RangeConfig

    private let lock = NSLock()
    private var proxyPolicy: ProxyPolicy
    private var trustPolicy: TrustPolicy
    private var session: URLSession

    public init(
        config: RangeConfig = RangeConfig(),
        proxyPolicy: ProxyPolicy = .system,
        trustPolicy: TrustPolicy = .system
    ) {
        self.config = config
        self.proxyPolicy = proxyPolicy
        self.trustPolicy = trustPolicy
        self.session = Self.makeSession(proxyPolicy: proxyPolicy, trustPolicy: trustPolicy)
    }

    deinit {
        session.invalidateAndCancel()
    }

    public func setProxyPolicy(_ policy: ProxyPolicy) {
        lock.lock()
        guard proxyPolicy != policy else {
            lock.unlock()
            return
        }
        proxyPolicy = policy
        let next = Self.makeSession(proxyPolicy: proxyPolicy, trustPolicy: trustPolicy)
        let old = session
        session = next
        lock.unlock()
        // 策略切换仅影响后续请求，避免正在跑的请求被静默改代理。
        old.finishTasksAndInvalidate()
    }

    public func setTrustPolicy(_ policy: TrustPolicy) {
        lock.lock()
        guard trustPolicy != policy else {
            lock.unlock()
            return
        }
        trustPolicy = policy
        let next = Self.makeSession(proxyPolicy: proxyPolicy, trustPolicy: trustPolicy)
        let old = session
        session = next
        lock.unlock()
        old.finishTasksAndInvalidate()
    }

    public func currentProxyPolicy() -> ProxyPolicy {
        lock.lock()
        defer { lock.unlock() }
        return proxyPolicy
    }

    public func currentTrustPolicy() -> TrustPolicy {
        lock.lock()
        defer { lock.unlock() }
        return trustPolicy
    }

    public func fetchHealth() async throws -> EchoResult {
        try await fetchEcho(
            path: "/api/v1/health",
            query: [:],
            method: "GET",
            headers: [:],
            body: nil,
            endpoint: .http
        )
    }

    public func fetchEcho(
        path: String = "/api/v1/echo",
        query: [String: String] = [:],
        method: String = "GET",
        headers: [String: String] = [:],
        body: Data? = nil,
        endpoint: RangeEndpoint = .http
    ) async throws -> EchoResult {
        guard let url = config.url(endpoint: endpoint, path: path, query: query) else {
            throw ScenarioError.invalidURL("\(endpoint.rawValue)://\(config.host)\(path)")
        }
        var request = URLRequest(url: url, timeoutInterval: 30)
        request.httpMethod = method.uppercased()
        request.httpBody = body
        for (field, value) in headers {
            request.setValue(value, forHTTPHeaderField: field)
        }

        let start = Date()
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await currentSession().data(for: request)
        } catch {
            // URLError 原样上抛，便于区分证书取消、超时、代理拒绝等网络栈错误。
            throw error
        }
        guard let httpResponse = response as? HTTPURLResponse else {
            throw ScenarioError.invalidResponse
        }
        var headerMap: [String: String] = [:]
        for (key, value) in httpResponse.allHeaderFields {
            headerMap[String(describing: key)] = String(describing: value)
        }
        let elapsed = Int(Date().timeIntervalSince(start) * 1_000)
        return EchoResult(
            url: httpResponse.url?.absoluteString ?? url.absoluteString,
            statusCode: httpResponse.statusCode,
            headers: headerMap,
            body: data,
            elapsedMilliseconds: elapsed
        )
    }

    public func openWebSocket(
        path: String = "/ws/echo",
        query: [String: String] = [:],
        endpoint: RangeEndpoint = .http,
        protocols: [String] = []
    ) async throws -> WebSocketClient {
        guard let url = config.webSocketURL(endpoint: endpoint, path: path, query: query) else {
            throw ScenarioError.invalidURL("WebSocket path=\(path), endpoint=\(endpoint.rawValue)")
        }
        // 抓包点：URLSessionWebSocketTask 同样走当前 URLSession 的 connectionProxyDictionary。
        let task = protocols.isEmpty
            ? currentSession().webSocketTask(with: url)
            : currentSession().webSocketTask(with: url, protocols: protocols)
        return WebSocketClient(task: task)
    }

    private func currentSession() -> URLSession {
        lock.lock()
        defer { lock.unlock() }
        return session
    }

    private static func makeSession(proxyPolicy: ProxyPolicy, trustPolicy: TrustPolicy) -> URLSession {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.connectionProxyDictionary = ProxyConfigurationBuilder.dictionary(for: proxyPolicy)
        configuration.requestCachePolicy = .reloadIgnoringLocalCacheData
        configuration.timeoutIntervalForRequest = 30
        configuration.timeoutIntervalForResource = 120
        let delegate = TrustChallengeDelegate(policy: trustPolicy)
        return URLSession(configuration: configuration, delegate: delegate, delegateQueue: nil)
    }

    internal static func rootCACertificate() -> SecCertificate? {
        let body = EmbeddedCertificates.rootCAPEM
            .split(separator: "\n")
            .map { $0.trimmingCharacters(in: .whitespaces) }
            .filter { !$0.isEmpty && !$0.hasPrefix("-----") }
            .joined()
        guard let der = Data(base64Encoded: body) else { return nil }
        return SecCertificateCreateWithData(nil, der as CFData)
    }
}

private final class TrustChallengeDelegate: NSObject, URLSessionDelegate {
    private let lock = NSLock()
    private let policy: TrustPolicy

    init(policy: TrustPolicy) {
        self.policy = policy
    }

    func urlSession(
        _ session: URLSession,
        didReceive challenge: URLAuthenticationChallenge,
        completionHandler: @escaping (URLSession.AuthChallengeDisposition, URLCredential?) -> Void
    ) {
        guard challenge.protectionSpace.authenticationMethod == NSURLAuthenticationMethodServerTrust,
              let trust = challenge.protectionSpace.serverTrust else {
            // 非服务端证书挑战（例如 HTTP Basic / mTLS 客户端证书请求）走默认处理。
            completionHandler(.performDefaultHandling, nil)
            return
        }

        // URLSession 传入的 trust 自带当前 host 的 SSL policy（含 SAN/域名匹配），后续只调整信任锚。
        switch policy {
        case .system:
            // 抓包点：默认系统信任库；目标为自签证书且未受系统信任时这里会被系统拒绝。
            completionHandler(.performDefaultHandling, nil)

        case .pinnedCA:
            guard let anchor = URLSessionScenarioClient.rootCACertificate(),
                  SecTrustSetAnchorCertificates(trust, [anchor] as CFArray) == errSecSuccess else {
                completionHandler(.cancelAuthenticationChallenge, nil)
                return
            }
            // 仅信任内嵌 CA，不信任系统 CA，因此抓包点：叮咚 MITM CA 签发的证书应被拒绝。
            SecTrustSetAnchorCertificatesOnly(trust, true)
            if SecTrustEvaluateWithError(trust, nil) {
                completionHandler(.useCredential, URLCredential(trust: trust))
            } else {
                completionHandler(.cancelAuthenticationChallenge, nil)
            }

        case .pinnedSPKI(let pin):
            // 抓包点：即使链上 CA 被系统/用户信任，只要证书链上没有匹配的 SPKI 也拒绝（叮咚 MITM 抓不到）。
            if SPKIPinning.matches(pin: pin, trust: trust) {
                completionHandler(.useCredential, URLCredential(trust: trust))
            } else {
                completionHandler(.cancelAuthenticationChallenge, nil)
            }

        case .insecure:
            // 抓包点：显式使用服务端 trust 构造 credential（不是 .performDefaultHandling），忽略一切证书错误。
            // 仅限靶场测试，正式业务严禁使用。
            completionHandler(.useCredential, URLCredential(trust: trust))
        }
    }
}

internal enum SPKIPinning {
    static func normalizedBase64(_ pin: String) -> String {
        var value = pin.trimmingCharacters(in: .whitespacesAndNewlines)
        if value.lowercased().hasPrefix("sha256/") {
            value = String(value.dropFirst(7))
        }
        return value.components(separatedBy: .whitespacesAndNewlines).joined()
    }

    static func matches(pin: String, trust: SecTrust) -> Bool {
        let expected = normalizedBase64(pin)
        guard !expected.isEmpty else { return false }
        // SecTrustCopyCertificateChain（macOS 10.15 / iOS 13+）：按叶子到根顺序检查链上证书。
        let chain = (SecTrustCopyCertificateChain(trust) as? [SecCertificate]) ?? []
        for certificate in chain {
            let candidates = pinCandidates(for: certificate)
            if candidates.contains(expected) {
                return true
            }
        }
        return false
    }

    private static func pinCandidates(for certificate: SecCertificate) -> Set<String> {
        var result = Set<String>()
        // 标准定义：SHA-256(SubjectPublicKeyInfo DER) -> Base64，与 src/shared/certs/pins.txt 对齐。
        let certDER = SecCertificateCopyData(certificate) as Data
        if let spki = extractSPKIDER(from: certDER) {
            result.insert(Data(SHA256.hash(data: spki)).base64EncodedString())
        }
        // 兼容直接对 SecKeyCopyExternalRepresentation 原始公钥字节做哈希的自定义 pin 工具。
        if let publicKey = SecCertificateCopyKey(certificate),
           let keyData = SecKeyCopyExternalRepresentation(publicKey, nil) {
            result.insert(Data(SHA256.hash(data: keyData as Data)).base64EncodedString())
        }
        return result
    }

    // MARK: - 最小 DER TLV 解析：Certificate -> TBSCertificate -> subjectPublicKeyInfo（精确原始编码字节）

    private struct TLV {
        let tag: UInt8
        let totalLength: Int
        let contentStart: Int
        let contentLength: Int
    }

    private static func extractSPKIDER(from certificateDER: Data) -> Data? {
        let bytes = [UInt8](certificateDER)
        guard let outer = readTLV(bytes, at: 0), outer.tag == 0x30,
              let tbs = readTLV(bytes, at: outer.contentStart), tbs.tag == 0x30 else {
            return nil
        }
        var cursor = tbs.contentStart
        let tbsEnd = tbs.contentStart + tbs.contentLength
        // TBSCertificate 第一个字段可选 [0] version（tag 0xA0）。
        if cursor < tbsEnd, let version = readTLV(bytes, at: cursor), version.tag == 0xA0 {
            cursor += version.totalLength
        }
        // 跳过 serialNumber、signature、issuer、validity、subject 共 5 个强制字段后即 SPKI。
        for _ in 0..<5 {
            guard cursor < tbsEnd, let field = readTLV(bytes, at: cursor) else { return nil }
            cursor += field.totalLength
        }
        guard cursor < tbsEnd, let spki = readTLV(bytes, at: cursor), spki.tag == 0x30 else {
            return nil
        }
        return certificateDER.subdata(in: cursor..<(cursor + spki.totalLength))
    }

    private static func readTLV(_ bytes: [UInt8], at offset: Int) -> TLV? {
        guard offset >= 0, offset + 2 <= bytes.count else { return nil }
        let tag = bytes[offset]
        var index = offset + 1
        let first = Int(bytes[index])
        index += 1
        let contentLength: Int
        if (first & 0x80) == 0 {
            contentLength = first
        } else {
            let count = first & 0x7F
            guard count > 0, count <= 4, index + count <= bytes.count else { return nil }
            var value = 0
            for _ in 0..<count {
                value = (value << 8) | Int(bytes[index])
                index += 1
            }
            contentLength = value
        }
        let headerLength = index - offset
        guard contentLength >= 0, offset + headerLength + contentLength <= bytes.count else {
            return nil
        }
        return TLV(
            tag: tag,
            totalLength: headerLength + contentLength,
            contentStart: offset + headerLength,
            contentLength: contentLength
        )
    }
}
