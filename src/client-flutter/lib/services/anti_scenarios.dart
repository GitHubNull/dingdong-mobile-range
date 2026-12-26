import 'package:dd_mobile_range/sha256.dart';

import 'range_client.dart';

extension AntiScenarios on RangeClient {
  Future<void> httpsCertTrustTest() => runRequest(
        'HTTPS 证书信任测试 /api/v1/echo',
        method: 'GET',
        uri: httpsUri('/api/v1/echo?tls_test=1'),
        extraNote: '当前证书信任策略：${trustPolicyLabel(configProvider().trustPolicy)}。'
            '若开启叮咚 MITM：pin_ca 应握手失败；system/user_ca 在未装系统级 CA 时失败；'
            'insecure 可成功建立 TLS（适合观察抓包与绕过的差异）。',
      );

  Future<void> proxyCheckNormal() => runRequest(
        'proxy-check 普通',
        method: 'GET',
        uri: httpUri('/api/v1/anti/proxy-check'),
        extraNote: '观察响应 JSON 中 proxy_hint 与 signals：代理特征来自 Via / X-Forwarded-* 等头。',
      );

  Future<void> proxyCheckBlock() => runRequest(
        'proxy-check?block=1',
        method: 'GET',
        uri: httpUri('/api/v1/anti/proxy-check?block=1'),
        extraNote: '若服务端判定存在代理特征（proxy_hint=true），将返回 403 PROXY_DETECTED。',
      );

  Future<void> uaCheckDefault() => runRequest(
        'UA 检测（默认 Dart UA，预期 403）',
        method: 'GET',
        uri: httpUri('/api/v1/anti/ua-check'),
        extraNote: '不设置 User-Agent，dart:io 默认 UA 不含 DDRange/，预期 UA_BLOCKED 403。',
      );

  Future<void> uaCheckCustom() => runRequest(
        'UA 检测（User-Agent: DDRange/1.0，预期 200）',
        method: 'GET',
        uri: httpUri('/api/v1/anti/ua-check'),
        headers: {'User-Agent': 'DDRange/1.0'},
      );

  Future<void> headerSignGood() {
    final token = 'flutter_${DateTime.now().millisecondsSinceEpoch}';
    final sign = sha256Hex('$token|dd-salt');
    return runRequest(
      '签名头（正确签名，预期 200）',
      method: 'GET',
      uri: httpUri('/api/v1/anti/header-sign'),
      headers: {'X-Range-Token': token, 'X-Range-Sign': sign},
      extraNote: 'X-Range-Token: $token\nX-Range-Sign: $sign (sha256(token + "|dd-salt"))',
    );
  }

  Future<void> headerSignBad() {
    const token = 'flutter_bad_token';
    return runRequest(
      '签名头（错误签名，预期 403）',
      method: 'GET',
      uri: httpUri('/api/v1/anti/header-sign'),
      headers: {'X-Range-Token': token, 'X-Range-Sign': '0' * 64},
      extraNote: '故意提供不匹配签名；叮咚重放/改包若破坏签名也会触发同样失败。',
    );
  }

  Future<void> mtlsInfo() {
    final cfg = configProvider().snapshot();
    return runRequest(
      'mTLS 双向认证 /api/v1/anti/mtls-info (端口 ${cfg.mtlsPort})',
      method: 'GET',
      uri: cfg.mtlsUri('/api/v1/anti/mtls-info'),
      securityContext: createMtlsContext(),
      extraNote: '已加载内嵌 ca.crt + client.crt + client.key（SecurityContext 双向认证），'
          '并应用当前代理策略（proxy=${cfg.proxyPolicy.name}）。成功时响应 client_cn=dd-range-client。',
    );
  }
}
