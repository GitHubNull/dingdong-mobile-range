import 'dart:convert';
import 'dart:typed_data';

import 'range_client.dart';

extension HttpScenarios on RangeClient {
  Future<void> getHealth() =>
      runRequest('GET /api/v1/health', method: 'GET', uri: httpUri('/api/v1/health'));

  Future<void> getScenarios() =>
      runRequest('GET /api/v1/scenarios', method: 'GET', uri: httpUri('/api/v1/scenarios'));

  Future<void> getEcho() => runRequest(
        'GET /api/v1/echo',
        method: 'GET',
        uri: httpUri('/api/v1/echo?from=flutter&ts=${DateTime.now().millisecondsSinceEpoch}'),
      );

  Future<void> postJsonEcho() => runRequest(
        'POST /api/v1/json/echo',
        method: 'POST',
        uri: httpUri('/api/v1/json/echo'),
        headers: {'Content-Type': 'application/json; charset=utf-8'},
        body: utf8.encode(jsonEncode({
          'source': 'flutter-dd-range',
          'msg': '你好叮咚靶场 🚀',
          'seq': 1,
          'nested': {'ok': true, 'values': [1, 2, 3]},
        })),
      );

  Future<void> postForm() => runRequest(
        'POST /api/v1/form',
        method: 'POST',
        uri: httpUri('/api/v1/form'),
        headers: {'Content-Type': 'application/x-www-form-urlencoded'},
        body: utf8.encode('username=flutter&token=range%2B123&agree=on'),
      );

  Future<void> uploadMultipart() {
    const boundary = '----DingdongFlutterBoundary7MA4YWxk';
    final builder = BytesBuilder(copy: false);

    void addText(String s) => builder.add(utf8.encode(s));
    void addFile(String field, String filename, String contentType, List<int> content) {
      addText('--$boundary\r\n'
          'Content-Disposition: form-data; name="$field"; filename="$filename"\r\n'
          'Content-Type: $contentType\r\n\r\n');
      builder.add(content);
      addText('\r\n');
    }

    addText('--$boundary\r\nContent-Disposition: form-data; name="caption"\r\n\r\n');
    addText('Flutter 手工 multipart 上传\r\n');
    final file1 = utf8.encode('hello dingdong range, file A content\n');
    final file2 = Uint8List.fromList(List<int>.generate(256, (i) => (i * 7) & 0xff));
    addFile('file_a', 'hello_a.txt', 'text/plain', file1);
    addFile('file_b', 'binary_b.bin', 'application/octet-stream', file2);
    addText('--$boundary--\r\n');

    return runRequest(
      'POST /api/v1/upload (2 个内存文件)',
      method: 'POST',
      uri: httpUri('/api/v1/upload'),
      headers: {'Content-Type': 'multipart/form-data; boundary=$boundary'},
      body: builder.takeBytes(),
    );
  }

  Future<void> downloadBin() => runRequest(
        'GET /api/v1/download?type=bin&size=512',
        method: 'GET',
        uri: httpUri('/api/v1/download?type=bin&size=512'),
        binary: true,
        extraNote: '按原始字节流读取，不做 UTF-8 解码；长度与简单 FNV32 校验如上。',
      );

  Future<void> getGzip() => runRequest(
        'GET /api/v1/gzip?size=32',
        method: 'GET',
        uri: httpUri('/api/v1/gzip?size=32'),
        binary: true,
        extraNote: 'dart:io HttpClient 默认 autoUncompress=true，会自动解压 gzip，'
            '上方统计的是解压后的字节数（Content-Encoding 头也会被自动移除）。',
      );

  Future<void> getLarge() => runRequest(
        'GET /api/v1/large?mb=1',
        method: 'GET',
        uri: httpUri('/api/v1/large?mb=1'),
        binary: true,
      );

  Future<void> getSlow() => runRequest(
        'GET /api/v1/slow?ms=3000',
        method: 'GET',
        uri: httpUri('/api/v1/slow?ms=3000'),
      );

  Future<void> status418() => runRequest(
        '状态码 418',
        method: 'GET',
        uri: httpUri('/api/v1/status/418'),
      );

  Future<void> status500() => runRequest(
        '状态码 500',
        method: 'GET',
        uri: httpUri('/api/v1/status/500'),
      );

  Future<void> redirectChain() => runRequest(
        'GET /api/v1/redirect?n=3',
        method: 'GET',
        uri: httpUri('/api/v1/redirect?n=3'),
        followRedirects: true,
        extraNote: 'followRedirects=true，重定向链见上方 redirects 列表。',
      );

  Future<void> cookieFlow() async {
    final value = 'flutter_${DateTime.now().millisecondsSinceEpoch}';
    String cookiePair = '';
    await runRequest(
      'Cookie 1/2：种下 Set-Cookie',
      method: 'GET',
      uri: httpUri('/api/v1/cookies/set?name=dd_session&value=$value'),
      onHeaders: (res) {
        cookiePair = res.cookies.map((c) => '${c.name}=${c.value}').join('; ');
      },
    );
    await runRequest(
      'Cookie 2/2：带 Cookie 头读取',
      method: 'GET',
      uri: httpUri('/api/v1/cookies'),
      headers: {if (cookiePair.isNotEmpty) 'Cookie': cookiePair},
      extraNote: '手动携带请求头 Cookie: $cookiePair（HttpClient 的 response.cookies 已在上一请求打印）',
    );
  }

  Future<void> basicAuth() async {
    final good = base64Encode(utf8.encode('admin:range123'));
    final bad = base64Encode(utf8.encode('admin:wrongpass'));
    await runRequest(
      'Basic 认证（正确密码 admin:range123）',
      method: 'GET',
      uri: httpUri('/api/v1/auth/basic'),
      headers: {'Authorization': 'Basic $good'},
    );
    await runRequest(
      'Basic 认证（错误密码 admin:wrongpass，预期 401）',
      method: 'GET',
      uri: httpUri('/api/v1/auth/basic'),
      headers: {'Authorization': 'Basic $bad'},
    );
  }

  Future<void> bearerAuth() => runRequest(
        'Bearer 认证',
        method: 'GET',
        uri: httpUri('/api/v1/auth/bearer'),
        headers: {'Authorization': 'Bearer test-range-token'},
      );

  Future<void> apiKeyAuth() => runRequest(
        'API Key 认证',
        method: 'GET',
        uri: httpUri('/api/v1/auth/apikey'),
        headers: {'X-API-Key': 'range-key-123'},
      );

  Future<void> httpsHttp2Probe() => runRequest(
        'HTTPS /api/v1/http2 探测',
        method: 'GET',
        uri: httpsUri('/api/v1/http2'),
        extraNote: 'dart:io HttpClient 在 Android 上默认走 HTTP/1.1（不协商 h2 ALPN 优先级），'
            '实际协议以响应 JSON 的 proto/alpn 字段与下方响应头为准。',
      );
}
