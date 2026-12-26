import Foundation

/// 靶场原生场景客户端接口。后续 UI 层只依赖此协议，便于替换 mock 或不同网络内核。
public protocol ScenarioClient: AnyObject {
    func setProxyPolicy(_ policy: ProxyPolicy)
    func setTrustPolicy(_ policy: TrustPolicy)
    func currentProxyPolicy() -> ProxyPolicy
    func currentTrustPolicy() -> TrustPolicy

    /// 非 2xx 也返回 EchoResult，网络/TLS 失败才 throw。
    func fetchEcho(
        path: String,
        query: [String: String],
        method: String,
        headers: [String: String],
        body: Data?,
        endpoint: RangeEndpoint
    ) async throws -> EchoResult

    func fetchHealth() async throws -> EchoResult

    func openWebSocket(
        path: String,
        query: [String: String],
        endpoint: RangeEndpoint,
        protocols: [String]
    ) async throws -> WebSocketClient
}

public extension ScenarioClient {
    /// 协议类型上的便捷 echo 入口（HTTP 端口 GET）；完整参数请直接调用协议要求方法。
    func fetchEcho(
        path: String = "/api/v1/echo",
        query: [String: String] = [:]
    ) async throws -> EchoResult {
        try await fetchEcho(path: path, query: query, method: "GET", headers: [:], body: nil, endpoint: .http)
    }

    /// 协议类型上的便捷 WebSocket 入口（默认 /ws/echo）；完整参数请调用协议要求方法。
    func openWebSocket(
        path: String = "/ws/echo",
        query: [String: String] = [:]
    ) async throws -> WebSocketClient {
        try await openWebSocket(path: path, query: query, endpoint: .http, protocols: [])
    }
}
