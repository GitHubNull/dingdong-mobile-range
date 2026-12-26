import 'dart:async';

import 'package:flutter/material.dart';

import '../services/anti_scenarios.dart';
import '../services/http_scenarios.dart';
import '../services/range_client.dart';
import '../services/stream_scenarios.dart';
import '../widgets/config_panel.dart';
import '../widgets/log_panel.dart';
import '../widgets/scenario_panel.dart';

class RangeHomePage extends StatefulWidget {
  const RangeHomePage({super.key});

  @override
  State<RangeHomePage> createState() => RangeHomePageState();
}

class RangeHomePageState extends State<RangeHomePage> {
  final RangeConfig _config = RangeConfig();
  late final RangeClient _client;
  final List<LogEntry> _logs = <LogEntry>[];
  final ScrollController _logScrollCtrl = ScrollController();
  bool _insecureWarned = false;
  bool _disposed = false;

  @override
  void initState() {
    super.initState();
    _client = RangeClient(configProvider: _config.snapshot, log: _appendLog);
  }

  @override
  void dispose() {
    _disposed = true;
    unawaited(_client.closeAll(silent: true));
    _logScrollCtrl.dispose();
    super.dispose();
  }

  void _appendLog(String status, String message) {
    if (!mounted || _disposed) return;
    setState(() {
      _logs.add(LogEntry(time: DateTime.now(), status: status, message: message));
      if (_logs.length > 600) {
        _logs.removeRange(0, _logs.length - 600);
      }
    });
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (_logScrollCtrl.hasClients) {
        _logScrollCtrl.animateTo(
          _logScrollCtrl.position.maxScrollExtent,
          duration: const Duration(milliseconds: 120),
          curve: Curves.easeOut,
        );
      }
    });
  }

  void _run(Future<void> Function() action) {
    unawaited(Future<void>.sync(action).catchError((Object e) {
      _appendLog('失败', '未捕获异常: $e');
    }));
  }

  Future<void> _onTrustChanged() async {
    if (_config.trustPolicy == TrustPolicy.insecure && !_insecureWarned) {
      _insecureWarned = true;
      await showDialog<void>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: const Text('安全警告：insecure 模式'),
          content: const Text('当前已启用 badCertificateCallback 恒为 true，将忽略所有证书错误。\n\n'
              '这会允许叮咚等 MITM 代理直接解密 HTTPS 流量。仅限本靶场测试使用，请勿在正式应用中使用！'),
          actions: [
            FilledButton(
              onPressed: () => Navigator.of(ctx).pop(),
              child: const Text('我已知晓，仅限靶场'),
            ),
          ],
        ),
      );
    }
  }

  Future<void> _onPinSpkiTap() async {
    await showDialog<void>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('关于 pin_spki（公钥哈希绑定）'),
        content: const Text('Dart IO 原生不直接支持 SPKI pin（无证书公钥哈希回调接口），'
            '请用 pin_ca 模拟证书绑定。\n\n本客户端选择 pin_spki 时将按 pin_ca 策略执行：'
            '仅信任内嵌靶场根 CA（ca.crt），拒绝其他 CA 签发的证书。'),
        actions: [
          FilledButton(
            onPressed: () => Navigator.of(ctx).pop(),
            child: const Text('明白了'),
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final handlers = <String, VoidCallback>{
      'health': () => _run(_client.getHealth),
      'scenarios': () => _run(_client.getScenarios),
      'echo': () => _run(_client.getEcho),
      'jsonEcho': () => _run(_client.postJsonEcho),
      'form': () => _run(_client.postForm),
      'upload': () => _run(_client.uploadMultipart),
      'download': () => _run(_client.downloadBin),
      'gzip': () => _run(_client.getGzip),
      'large': () => _run(_client.getLarge),
      'slow': () => _run(_client.getSlow),
      's418': () => _run(_client.status418),
      's500': () => _run(_client.status500),
      'redirect': () => _run(_client.redirectChain),
      'cookie': () => _run(_client.cookieFlow),
      'basic': () => _run(_client.basicAuth),
      'bearer': () => _run(_client.bearerAuth),
      'apikey': () => _run(_client.apiKeyAuth),
      'http2': () => _run(_client.httpsHttp2Probe),
      'chunked': () => _run(_client.chunkedStream),
      'sse': () => _run(_client.sseStream),
      'wsEcho': () => _run(_client.wsEcho),
      'wsChat': () => _run(_client.wsChat),
      'wsHeartbeat': () => _run(_client.wsHeartbeat),
      'tlsTrust': () => _run(_client.httpsCertTrustTest),
      'proxyNormal': () => _run(_client.proxyCheckNormal),
      'proxyBlock': () => _run(_client.proxyCheckBlock),
      'uaDefault': () => _run(_client.uaCheckDefault),
      'uaCustom': () => _run(_client.uaCheckCustom),
      'signGood': () => _run(_client.headerSignGood),
      'signBad': () => _run(_client.headerSignBad),
      'mtls': () => _run(_client.mtlsInfo),
    };

    return Scaffold(
      appBar: AppBar(
        title: const Text('叮咚靶场-Flutter', style: TextStyle(fontSize: 18)),
        actions: [
          TextButton.icon(
            onPressed: () => unawaited(_client.closeAll()),
            icon: const Icon(Icons.link_off, size: 18),
            label: const Text('断开长连接/WS'),
          ),
          const SizedBox(width: 4),
        ],
      ),
      body: SafeArea(
        child: Column(
          children: [
            Expanded(
              flex: 5,
              child: ListView(
                children: [
                  ConfigPanel(
                    config: _config,
                    onChanged: () {
                      setState(() {});
                      unawaited(_onTrustChanged());
                    },
                    onPinSpkiSelected: () => unawaited(_onPinSpkiTap()),
                  ),
                  ScenarioPanel(groups: buildScenarioGroups(handlers)),
                ],
              ),
            ),
            Expanded(
              flex: 4,
              child: LogPanel(
                logs: _logs,
                scrollController: _logScrollCtrl,
                onClear: () => setState(_logs.clear),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
