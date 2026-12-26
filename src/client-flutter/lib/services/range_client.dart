import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import '../certs.dart';

enum ProxyPolicy { system, direct, custom }

enum TrustPolicy { system, userCa, pinCa, pinSpki, insecure }

typedef RangeLogger = void Function(String status, String message);

class RangeConfig {
  String host = '10.0.2.2';
  int httpPort = 18081;
  int httpsPort = 18443;
  int mtlsPort = 18444;
  String proxyHost = '10.0.2.2';
  int proxyPort = 8080;
  ProxyPolicy proxyPolicy = ProxyPolicy.system;
  TrustPolicy trustPolicy = TrustPolicy.system;

  RangeConfig snapshot() => RangeConfig()
    ..host = host
    ..httpPort = httpPort
    ..httpsPort = httpsPort
    ..mtlsPort = mtlsPort
    ..proxyHost = proxyHost
    ..proxyPort = proxyPort
    ..proxyPolicy = proxyPolicy
    ..trustPolicy = trustPolicy;

  Uri httpUri(String path) => Uri.parse('http://$host:$httpPort$path');
  Uri httpsUri(String path) => Uri.parse('https://$host:$httpsPort$path');
  Uri mtlsUri(String path) => Uri.parse('https://$host:$mtlsPort$path');
}

String trustPolicyLabel(TrustPolicy p) => switch (p) {
      TrustPolicy.system => 'system（系统默认信任库）',
      TrustPolicy.userCa => 'user_ca（dart:io 系统信任库行为）',
      TrustPolicy.pinCa => 'pin_ca（仅信内嵌靶场 CA）',
      TrustPolicy.pinSpki => 'pin_spki（Dart IO 无原生 SPKI pin，并入 pin_ca）',
      TrustPolicy.insecure => 'insecure（忽略所有证书错误）',
    };

class RangeClient {
  RangeClient({required this.configProvider, required this.log});

  final RangeConfig Function() configProvider;
  final RangeLogger log;

  final Set<HttpClient> _clients = <HttpClient>{};
  final Set<WebSocket> _webSockets = <WebSocket>{};
  final Set<StreamSubscription<dynamic>> _subscriptions = <StreamSubscription<dynamic>>{};

  int get activeConnectionCount => _clients.length + _webSockets.length;

  Uri httpUri(String path) => configProvider().httpUri(path);
  Uri httpsUri(String path) => configProvider().httpsUri(path);

  void _applyProxy(HttpClient client, RangeConfig cfg) {
    switch (cfg.proxyPolicy) {
      case ProxyPolicy.system:
        // 不设置 findProxy：dart:io 默认直连，不读取 Android Wi-Fi 代理。
        break;
      case ProxyPolicy.direct:
        client.findProxy = (_) => 'DIRECT';
      case ProxyPolicy.custom:
        final proxy = 'PROXY ${cfg.proxyHost}:${cfg.proxyPort}';
        client.findProxy = (_) => proxy;
    }
  }

  HttpClient createHttpClient({SecurityContext? securityContext, bool applyTrustPolicy = true}) {
    final cfg = configProvider().snapshot();
    final effectiveContext = securityContext ??
        (applyTrustPolicy &&
                (cfg.trustPolicy == TrustPolicy.pinCa ||
                    cfg.trustPolicy == TrustPolicy.pinSpki)
            ? _pinnedContext()
            : null);
    final client = effectiveContext != null
        ? HttpClient(context: effectiveContext)
        : HttpClient();
    client.connectionTimeout = const Duration(seconds: 15);
    if (applyTrustPolicy && cfg.trustPolicy == TrustPolicy.insecure) {
      client.badCertificateCallback = (X509Certificate cert, String host, int port) => true;
    }
    _applyProxy(client, cfg);
    _clients.add(client);
    return client;
  }

  SecurityContext _pinnedContext() {
    final ctx = SecurityContext(withTrustedRoots: false);
    ctx.setTrustedCertificatesBytes(utf8.encode(caPem));
    return ctx;
  }

  SecurityContext createMtlsContext() {
    final ctx = SecurityContext(withTrustedRoots: false);
    ctx.setTrustedCertificatesBytes(utf8.encode(caPem));
    ctx.useCertificateChainBytes(utf8.encode(clientCertPem));
    ctx.usePrivateKeyBytes(utf8.encode(clientKeyPem));
    return ctx;
  }

  Future<void> closeClient(HttpClient client) async {
    if (_clients.remove(client)) {
      client.close(force: true);
    }
  }

  void trackSubscription(StreamSubscription<dynamic> sub) {
    _subscriptions.add(sub);
    sub.onDone(() => _subscriptions.remove(sub));
  }

  void trackWebSocket(WebSocket ws, HttpClient client) {
    _webSockets.add(ws);
    ws.done.then((_) {
      _webSockets.remove(ws);
      closeClient(client);
    }, onError: (_) {
      _webSockets.remove(ws);
      closeClient(client);
    });
  }

  Future<void> closeAll({bool silent = false}) async {
    for (final ws in List<WebSocket>.of(_webSockets)) {
      await ws.close();
      _webSockets.remove(ws);
    }
    for (final sub in List<StreamSubscription<dynamic>>.of(_subscriptions)) {
      await sub.cancel();
      _subscriptions.remove(sub);
    }
    for (final c in List<HttpClient>.of(_clients)) {
      await closeClient(c);
    }
    if (!silent) {
      log('断开', '已关闭全部活跃 WebSocket、SSE/chunked 订阅与 HttpClient');
    }
  }

  Future<List<int>> readAllBytes(HttpClientResponse response) async {
    final builder = BytesBuilder(copy: false);
    await response.forEach(builder.add);
    return builder.takeBytes();
  }

  String previewText(List<int> bytes, {int maxChars = 1200}) {
    final text = utf8.decode(bytes, allowMalformed: true);
    if (text.length <= maxChars) return text;
    return '${text.substring(0, maxChars)}…（共 ${bytes.length} 字节，预览已截断）';
  }

  String headersSummary(HttpClientResponse res) {
    final buf = StringBuffer();
    res.headers.forEach((name, values) {
      buf.write('  $name: ${values.join(', ')}\n');
    });
    final s = buf.toString();
    return s.isEmpty ? '  (无响应头)' : s.trimRight();
  }

  /// 通用一次性请求：每次按当前配置新建 HttpClient，结束后关闭。
  Future<void> runRequest(
    String label, {
    required String method,
    required Uri uri,
    Map<String, String>? headers,
    List<int>? body,
    bool followRedirects = true,
    bool binary = false,
    String? extraNote,
    SecurityContext? securityContext,
    void Function(HttpClientResponse res)? onHeaders,
  }) async {
    final cfg = configProvider().snapshot();
    final client = createHttpClient(securityContext: securityContext);
    final sw = Stopwatch()..start();
    try {
      log('请求', '$label [$method $uri] proxy=${cfg.proxyPolicy.name} trust=${cfg.trustPolicy.name}');
      final req = await client.openUrl(method, uri);
      req.followRedirects = followRedirects;
      if (headers != null) {
        headers.forEach((k, v) => req.headers.set(k, v));
      }
      if (body != null) {
        req.add(body);
      }
      final res = await req.close();
      onHeaders?.call(res);
      final bytes = await readAllBytes(res);
      sw.stop();
      final redirectInfo = res.redirects.isEmpty
          ? ''
          : ' | 重定向链(${res.redirects.length}): ${res.redirects.map((r) => '${r.statusCode}->${r.location}').join(' => ')}';
      final bodyDesc = binary
          ? '收到二进制 ${bytes.length} 字节, FNV32=0x${fnv1a32(bytes).toRadixString(16).padLeft(8, '0')}'
          : 'body(${bytes.length}B): ${previewText(bytes)}';
      final note = extraNote == null ? '' : '\n备注：$extraNote';
      log(
        '${res.statusCode}',
        '$label 完成 ${sw.elapsedMilliseconds}ms | $method $uri$redirectInfo\n'
        '${headersSummary(res)}\n$bodyDesc$note',
      );
    } on HandshakeException catch (e) {
      sw.stop();
      log('TLS失败', '$label HandshakeException/CertificateException (${sw.elapsedMilliseconds}ms):\n$e\n'
          '提示：host=10.0.2.2 不在服务端证书 SAN 内（SAN 含 localhost/127.0.0.1/局域网 IP），'
          'pin_ca 校验域名或 MITM 证书失败均属预期可观察现象；可切 insecure 对比。');
    } catch (e) {
      sw.stop();
      log('失败', '$label 异常 (${sw.elapsedMilliseconds}ms): $e');
    } finally {
      await closeClient(client);
    }
  }

  static int fnv1a32(List<int> bytes) {
    int hash = 0x811c9dc5;
    for (final b in bytes) {
      hash ^= b;
      hash = (hash * 0x01000193) & 0xffffffff;
    }
    return hash;
  }

  Uint8List bytesOf(String s) => Uint8List.fromList(utf8.encode(s));
}
