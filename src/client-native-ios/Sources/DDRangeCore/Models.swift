import Foundation

/// 网络代理策略：对应 URLSessionConfiguration.connectionProxyDictionary。
public enum ProxyPolicy: Codable, Equatable, Sendable {
    /// 传 nil 给 connectionProxyDictionary，遵循系统 Wi-Fi 代理 / 全局网络设置。
    case system
    /// 显式关闭 HTTP/HTTPS 代理，用于测试绕过系统代理的直连表现。
    case direct
    /// 显式指定 HTTP 代理（同时映射 HTTP 与 HTTPS CONNECT 代理）。
    case custom(host: String, port: Int)
}

/// 服务端证书信任策略，仅在 URLSession 服务端信任挑战中生效。
public enum TrustPolicy: Codable, Equatable, Sendable {
    case system
    case pinnedCA
    case pinnedSPKI(String)
    case insecure
}

public enum RangeEndpoint: String, Codable, Equatable, Sendable {
    case http
    case https
    case mtls
}

/// 靶场连接配置。默认端口与 contracts.md §1 保持一致。
public struct RangeConfig: Codable, Equatable, Sendable {
    public var host: String
    public var httpPort: Int
    public var httpsPort: Int
    public var mtlsPort: Int

    public init(
        host: String = "10.0.2.2",
        httpPort: Int = 18081,
        httpsPort: Int = 18443,
        mtlsPort: Int = 18444
    ) {
        self.host = host
        self.httpPort = httpPort
        self.httpsPort = httpsPort
        self.mtlsPort = mtlsPort
    }

    public func url(
        endpoint: RangeEndpoint = .http,
        path: String = "/",
        query: [String: String] = [:]
    ) -> URL? {
        switch endpoint {
        case .http:
            return makeURL(scheme: "http", port: httpPort, path: path, query: query)
        case .https:
            return makeURL(scheme: "https", port: httpsPort, path: path, query: query)
        case .mtls:
            return makeURL(scheme: "https", port: mtlsPort, path: path, query: query)
        }
    }

    public func webSocketURL(
        endpoint: RangeEndpoint = .http,
        path: String = "/ws/echo",
        query: [String: String] = [:]
    ) -> URL? {
        switch endpoint {
        case .http:
            return makeURL(scheme: "ws", port: httpPort, path: path, query: query)
        case .https, .mtls:
            let port = endpoint == .https ? httpsPort : mtlsPort
            return makeURL(scheme: "wss", port: port, path: path, query: query)
        }
    }

    private func makeURL(scheme: String, port: Int, path: String, query: [String: String]) -> URL? {
        let trimmed = host.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty,
              port > 0, port <= 65535,
              trimmed.rangeOfCharacter(from: .whitespacesAndNewlines) == nil,
              !trimmed.contains("/") else {
            return nil
        }
        // URLComponents.host 接收不带方括号的 IPv6 字面量，并自动生成方括号。
        let unwrappedHost: String
        if trimmed.hasPrefix("[") && trimmed.hasSuffix("]") {
            unwrappedHost = String(trimmed.dropFirst().dropLast())
        } else {
            unwrappedHost = trimmed
        }
        var components = URLComponents()
        components.scheme = scheme
        components.host = unwrappedHost
        components.port = port
        components.path = path.hasPrefix("/") ? path : "/" + path
        if !query.isEmpty {
            components.queryItems = query
                .sorted { $0.key < $1.key }
                .map { URLQueryItem(name: $0.key, value: $0.value) }
        }
        return components.url
    }
}

/// 通用请求/健康检查/echo 响应快照。非 2xx 状态码同样作为结果返回，便于测状态码场景。
public struct EchoResult: Codable, Equatable, Sendable {
    public let url: String
    public let statusCode: Int
    public let headers: [String: String]
    public let body: Data
    public let elapsedMilliseconds: Int

    public init(
        url: String,
        statusCode: Int,
        headers: [String: String],
        body: Data,
        elapsedMilliseconds: Int
    ) {
        self.url = url
        self.statusCode = statusCode
        self.headers = headers
        self.body = body
        self.elapsedMilliseconds = elapsedMilliseconds
    }

    public var bodyText: String {
        String(data: body, encoding: .utf8) ?? ""
    }
}

public enum ScenarioError: Error, LocalizedError, Equatable, Sendable {
    case invalidURL(String)
    case invalidResponse
    case tlsTrustFailed(String)
    case pinMismatch(String)
    case webSocketUnavailable(String)
    case httpStatus(Int)

    public var errorDescription: String? {
        switch self {
        case .invalidURL(let detail):
            return "非法 URL：\(detail)"
        case .invalidResponse:
            return "响应不是有效的 HTTPURLResponse"
        case .tlsTrustFailed(let detail):
            return "TLS 证书信任校验失败：\(detail)"
        case .pinMismatch(let detail):
            return "证书/SPKI pin 不匹配：\(detail)"
        case .webSocketUnavailable(let detail):
            return "WebSocket 不可用：\(detail)"
        case .httpStatus(let code):
            return "非预期 HTTP 状态码：\(code)"
        }
    }
}

/// 内嵌证书材料（与 contracts.md §2 一致）。
public enum EmbeddedCertificates {
    // 构建脚本同步 src/shared/certs/ca.crt；重新执行 scripts/gen-certs.sh 后必须同步更新。
    public static let rootCAPEM = """
        -----BEGIN CERTIFICATE-----
        MIIBsDCCAVegAwIBAgIBATAKBggqhkjOPQQDAjBAMR4wHAYDVQQKExVEaW5nZG9u
        ZyBTZWN1cml0eSBMYWIxHjAcBgNVBAMTFURpbmdkb25nTW9iaWxlUmFuZ2VDQTAe
        Fw0yNjEyMjUwNjI3MzNaFw0zNjEyMjYwNjI3MzNaMEAxHjAcBgNVBAoTFURpbmdk
        b25nIFNlY3VyaXR5IExhYjEeMBwGA1UEAxMVRGluZ2RvbmdNb2JpbGVSYW5nZUNB
        MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEa+QTkLPZQxGBXRPU8C8m3alTtP5o
        uZJpwo7Pu1Yck2Id7rmJCDlj4tnBGEFA96j5rarFb7jET/rAwImvUJr/gaNCMEAw
        DgYDVR0PAQH/BAQDAgGGMA8GA1UdEwEB/wQFMAMBAf8wHQYDVR0OBBYEFDFPsgal
        Gyh4kWsT4ybgcChi3EAXMAoGCCqGSM49BAMCA0cAMEQCICIUnTxQUuuy+my7NMJL
        kfrg5qpcZWf/aq68ymUG6hRFAiAmSuBdJO/itTdiE/34KxAUHzSq2EY4e9+otLMX
        OycMhQ==
        -----END CERTIFICATE-----
        """

    // 构建脚本同步 src/shared/certs/pins.txt（格式 sha256/<base64>）。
    public static let serverSPKIPin = "sha256/BKSSaJcu4FTGCsSqxNGmO7XGMqKbZA9Ht4FD6TPtDiU="
}
