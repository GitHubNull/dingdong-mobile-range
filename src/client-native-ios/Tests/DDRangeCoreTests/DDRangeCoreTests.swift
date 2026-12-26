import Foundation
import Security
import XCTest
@testable import DDRangeCore

final class DDRangeCoreTests: XCTestCase {
    func testProxyPolicyDictionaries() throws {
        XCTAssertNil(ProxyConfigurationBuilder.dictionary(for: .system))

        let direct = try XCTUnwrap(ProxyConfigurationBuilder.dictionary(for: .direct))
        XCTAssertEqual(direct["HTTPEnable"] as? Int, 0)
        XCTAssertEqual(direct["HTTPSEnable"] as? Int, 0)

        let custom = try XCTUnwrap(
            ProxyConfigurationBuilder.dictionary(for: .custom(host: "192.168.31.10", port: 8080))
        )
        XCTAssertEqual(custom["HTTPEnable"] as? Int, 1)
        XCTAssertEqual(custom["HTTPProxy"] as? String, "192.168.31.10")
        XCTAssertEqual(custom["HTTPPort"] as? Int, 8080)
        XCTAssertEqual(custom["HTTPSEnable"] as? Int, 1)
        XCTAssertEqual(custom["HTTPSProxy"] as? String, "192.168.31.10")
        XCTAssertEqual(custom["HTTPSPort"] as? Int, 8080)
    }

    func testRangeConfigURLGeneration() throws {
        let config = RangeConfig(host: "10.0.2.2")
        let http = try XCTUnwrap(config.url(endpoint: .http, path: "api/v1/echo", query: ["from": "ios test", "a": "1"]))
        XCTAssertEqual(http.scheme, "http")
        XCTAssertEqual(http.port, 18081)
        XCTAssertEqual(http.path, "/api/v1/echo")
        let query = URLComponents(url: http, resolvingAgainstBaseURL: false)?.queryItems ?? []
        XCTAssertTrue(query.contains(URLQueryItem(name: "from", value: "ios test")))
        XCTAssertTrue(query.contains(URLQueryItem(name: "a", value: "1")))

        XCTAssertEqual(config.url(endpoint: .https, path: "/api/v1/health")?.port, 18443)
        XCTAssertEqual(config.url(endpoint: .mtls, path: "/api/v1/anti/mtls-info")?.port, 18444)
        XCTAssertEqual(config.webSocketURL(endpoint: .http)?.scheme, "ws")
        XCTAssertEqual(config.webSocketURL(endpoint: .https)?.scheme, "wss")
        XCTAssertEqual(config.webSocketURL(endpoint: .mtls)?.port, 18444)

        let ipv6 = RangeConfig(host: "::1")
        XCTAssertEqual(ipv6.url(endpoint: .http)?.host, "::1")
        XCTAssertTrue(ipv6.url(endpoint: .http)?.absoluteString.contains("[::1]") == true)
        XCTAssertEqual(ipv6.url(endpoint: .http)?.port, 18081)

        XCTAssertNil(RangeConfig(host: "bad host").url())
        XCTAssertNil(RangeConfig(host: "").url())
        XCTAssertNil(RangeConfig(host: "127.0.0.1", httpPort: 0).url())
    }

    func testModelsCodableAndEquality() throws {
        let policies: [ProxyPolicy] = [
            .system,
            .direct,
            .custom(host: "127.0.0.1", port: 7890)
        ]
        for policy in policies {
            let decoded = try JSONDecoder().decode(ProxyPolicy.self, from: JSONEncoder().encode(policy))
            XCTAssertEqual(decoded, policy)
        }

        let trustPolicies: [TrustPolicy] = [
            .system,
            .pinnedCA,
            .pinnedSPKI(EmbeddedCertificates.serverSPKIPin),
            .insecure
        ]
        for trust in trustPolicies {
            let decoded = try JSONDecoder().decode(TrustPolicy.self, from: JSONEncoder().encode(trust))
            XCTAssertEqual(decoded, trust)
        }

        let result = EchoResult(
            url: "http://127.0.0.1:18081/api/v1/echo",
            statusCode: 200,
            headers: ["Content-Type": "application/json"],
            body: Data("{\"ok\":true}".utf8),
            elapsedMilliseconds: 12
        )
        let decodedResult = try JSONDecoder().decode(EchoResult.self, from: JSONEncoder().encode(result))
        XCTAssertEqual(decodedResult, result)
        XCTAssertEqual(decodedResult.bodyText, "{\"ok\":true}")
    }

    func testEmbeddedCertificateAndSPKIPinHelpers() throws {
        // 内嵌 PEM 必须能被 Security 解析为 X.509 证书（无需网络）。
        XCTAssertNotNil(URLSessionScenarioClient.rootCACertificate())

        let expected = "BKSSaJcu4FTGCsSqxNGmO7XGMqKbZA9Ht4FD6TPtDiU="
        XCTAssertEqual(SPKIPinning.normalizedBase64(" sha256/\(expected)\n"), expected)
        XCTAssertEqual(SPKIPinning.normalizedBase64(expected), expected)

        let certificate = try XCTUnwrap(URLSessionScenarioClient.rootCACertificate())
        var secTrust: SecTrust?
        let status = SecTrustCreateWithCertificates(certificate, SecPolicyCreateSSL(true, nil), &secTrust)
        let trust = try XCTUnwrap(secTrust)
        XCTAssertEqual(status, errSecSuccess)
        XCTAssertFalse(SPKIPinning.matches(pin: expected, trust: trust))
    }
}
