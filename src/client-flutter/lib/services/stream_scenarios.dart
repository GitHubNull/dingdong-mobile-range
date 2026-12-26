import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'range_client.dart';

extension StreamScenarios on RangeClient {
  Future<void> chunkedStream() async {
    final uri = httpUri('/api/v1/chunked?chunks=5&interval_ms=200');
    final client = createHttpClient();
    final sw = Stopwatch()..start();
    log('流式', 'chunked 开始订阅 $uri（边收到边追加）');
    try {
      final req = await client.openUrl('GET', uri);
      final res = await req.close();
      log('${res.statusCode}', 'chunked 响应头到达，Transfer-Encoding=${res.headers.value(HttpHeaders.transferEncodingHeader)}');
      int count = 0;
      int total = 0;
      final completer = Completer<void>();
      late final StreamSubscription<List<int>> sub;
      sub = res.listen(
        (chunk) {
          count++;
          total += chunk.length;
          log('chunk#$count', 't=${sw.elapsedMilliseconds}ms 收到 ${chunk.length}B: ${utf8.decode(chunk, allowMalformed: true).trim()}');
        },
        onError: (Object e) {
          log('失败', 'chunked 流错误: $e');
          if (!completer.isCompleted) completer.complete();
        },
        onDone: () {
          log('完成', 'chunked 流结束：共 $count 次数据事件，累计 $total 字节，耗时 ${sw.elapsedMilliseconds}ms');
          if (!completer.isCompleted) completer.complete();
        },
      );
      trackSubscription(sub);
      await completer.future;
    } catch (e) {
      log('失败', 'chunked 异常: $e');
    } finally {
      await closeClient(client);
    }
  }

  Future<void> sseStream() async {
    final uri = httpUri('/api/v1/sse?count=5&interval_ms=300');
    final client = createHttpClient();
    log('SSE', '开始连接 $uri (Accept: text/event-stream)');
    try {
      final req = await client.openUrl('GET', uri);
      req.headers.set(HttpHeaders.acceptHeader, 'text/event-stream');
      final res = await req.close();
      log('${res.statusCode}', 'SSE 响应头到达 Content-Type=${res.headers.contentType}，按 \\n\\n 分割解析 data:');
      String buffer = '';
      int events = 0;
      final completer = Completer<void>();
      late final StreamSubscription<List<int>> sub;
      sub = res.listen(
        (chunk) {
          buffer += utf8.decode(chunk, allowMalformed: true);
          while (true) {
            final idx = buffer.indexOf('\n\n');
            if (idx < 0) break;
            final frame = buffer.substring(0, idx);
            buffer = buffer.substring(idx + 2);
            final dataLines = frame
                .split('\n')
                .where((line) => line.startsWith('data:'))
                .map((line) => line.substring(5).trimLeft())
                .toList();
            if (dataLines.isNotEmpty) {
              events++;
              log('SSE#$events', '实时收到帧 [$frame]\n  data=${dataLines.join('\n')}');
            }
          }
        },
        onError: (Object e) {
          log('失败', 'SSE 流错误: $e');
          if (!completer.isCompleted) completer.complete();
        },
        onDone: () {
          log('SSE', 'SSE 流结束，共收到 $events 条 data 事件');
          if (!completer.isCompleted) completer.complete();
        },
      );
      trackSubscription(sub);
      await completer.future;
    } catch (e) {
      log('失败', 'SSE 异常: $e');
    } finally {
      await closeClient(client);
    }
  }

  Future<WebSocket?> _connectWs(String path, String label) async {
    final uri = Uri.parse('ws://${configProvider().host}:${configProvider().httpPort}$path');
    final client = createHttpClient();
    try {
      log('WS', '$label 正在握手 $uri（customClient 共享当前代理策略）');
      final ws = await WebSocket.connect(uri.toString(), customClient: client);
      trackWebSocket(ws, client);
      log('WS', '$label 握手成功');
      return ws;
    } catch (e) {
      log('失败', '$label WebSocket 连接失败: $e');
      await closeClient(client);
      return null;
    }
  }

  Future<void> wsEcho() async {
    final ws = await _connectWs('/ws/echo', 'WS Echo');
    if (ws == null) return;
    ws.listen(
      (data) {
        if (data is List<int>) {
          log('WS收', 'echo 收到二进制帧 ${data.length}B: ${data.take(32).toList()}');
        } else {
          log('WS收', 'echo 收到文本帧: $data');
        }
      },
      onError: (Object e) => log('失败', 'WS echo 错误: $e'),
      onDone: () => log('WS', 'WS echo 已关闭 (code=${ws.closeCode})'),
    );
    // 把内部 listener 也纳入统一管理，确保「断开长连接/WS」立即终止订阅
    ws.pingInterval = const Duration(seconds: 5);
    ws.add('你好，叮咚 WS Echo！');
    log('WS发', '已发送文本帧: 你好，叮咚 WS Echo！');
    ws.add(jsonEncode({'op': 'info'}));
    log('WS发', '已发送信息查询: {"op":"info"}');
    final binary = Uint8List.fromList([0x00, 0xFF, 0x10, 0x7F, 0x80, 0x42, 0x44]);
    ws.add(binary);
    log('WS发', '已发送二进制帧 ${binary.length}B: $binary');
  }

  Future<void> wsChat() async {
    final ws = await _connectWs('/ws/chat?room=flutter&name=flutter_user', 'WS Chat');
    if (ws == null) return;
    ws.listen(
      (data) => log('WS收', 'chat 广播: $data'),
      onError: (Object e) => log('失败', 'WS chat 错误: $e'),
      onDone: () => log('WS', 'WS chat 已关闭'),
    );
    await Future<void>.delayed(const Duration(milliseconds: 300));
    const msg = '大家好，来自 Flutter 靶场客户端的聊天消息！';
    ws.add(msg);
    log('WS发', '已向 /ws/chat 发送: $msg');
  }

  Future<void> wsHeartbeat() async {
    final ws = await _connectWs('/ws/heartbeat?interval_ms=1000', 'WS Heartbeat');
    if (ws == null) return;
    ws.listen(
      (data) => log('WS收', 'heartbeat 文本消息: $data'),
      onError: (Object e) => log('失败', 'WS heartbeat 错误: $e'),
      onDone: () => log('WS', 'WS heartbeat 已关闭（观察结束）'),
    );
    log('WS', 'heartbeat 观察中（每 1s 服务端 ping 控制帧自动回 pong 并回 RTT；5 秒后自动关闭）…');
    Timer(const Duration(seconds: 5), () async {
      log('WS', 'heartbeat 5 秒观察到期，主动关闭连接');
      await ws.close();
    });
  }
}
