import 'package:flutter/material.dart';

class ScenarioAction {
  const ScenarioAction(this.label, this.run, {this.highlight = false});
  final String label;
  final VoidCallback run;
  final bool highlight;
}

class ScenarioGroup {
  const ScenarioGroup({
    required this.title,
    required this.icon,
    required this.actions,
    this.subtitle,
    this.isAnti = false,
  });

  final String title;
  final IconData icon;
  final List<ScenarioAction> actions;
  final String? subtitle;
  final bool isAnti;
}

List<ScenarioGroup> buildScenarioGroups(Map<String, VoidCallback> handlers) {
  ScenarioAction a(String key, String label, {bool hl = false}) =>
      ScenarioAction(label, handlers[key]!, highlight: hl);

  return [
    ScenarioGroup(
      title: '基础 HTTP',
      icon: Icons.http,
      subtitle: 'REST 数据形态、编码压缩、状态码、重定向、Cookie 与认证',
      actions: [
        a('health', 'GET /health'),
        a('scenarios', 'GET /scenarios'),
        a('echo', 'GET /echo'),
        a('jsonEcho', 'POST JSON 回显'),
        a('form', 'POST 表单'),
        a('upload', 'POST 上传 2 文件'),
        a('download', 'GET 下载 bin 512'),
        a('gzip', 'GET gzip 32KB'),
        a('large', 'GET 大响应 1MB'),
        a('slow', 'GET 慢响应 3s'),
        a('s418', '状态码 418'),
        a('s500', '状态码 500'),
        a('redirect', '重定向 n=3'),
        a('cookie', 'Cookie 设置+读取'),
        a('basic', 'Basic 认证'),
        a('bearer', 'Bearer 认证'),
        a('apikey', 'API Key 认证'),
        a('http2', 'HTTPS /http2 探测'),
      ],
    ),
    ScenarioGroup(
      title: '流式与实时',
      icon: Icons.stream,
      subtitle: 'chunked / SSE 边收边打日志；WS 使用当前 HttpClient 代理配置',
      actions: [
        a('chunked', 'chunked 流式 (5段)', hl: true),
        a('sse', 'SSE 事件流 (5条)', hl: true),
        a('wsEcho', 'WS /ws/echo 文本+二进制', hl: true),
        a('wsChat', 'WS /ws/chat 聊天广播', hl: true),
        a('wsHeartbeat', 'WS /ws/heartbeat 心跳 5s', hl: true),
      ],
    ),
    ScenarioGroup(
      title: '反抓包对抗',
      icon: Icons.shield_outlined,
      isAnti: true,
      subtitle: '证书绑定、代理检测、UA 白名单、签名头与 mTLS 双向认证——观察叮咚抓包拦截效果',
      actions: [
        a('tlsTrust', 'HTTPS 证书信任测试', hl: true),
        a('proxyNormal', 'proxy-check 普通'),
        a('proxyBlock', 'proxy-check ?block=1'),
        a('uaDefault', 'UA 默认 (预期403)'),
        a('uaCustom', 'UA DDRange/1.0 (200)'),
        a('signGood', '正确签名头 (200)'),
        a('signBad', '错误签名头 (403)'),
        a('mtls', 'mTLS 双向认证 :18444', hl: true),
      ],
    ),
  ];
}

class ScenarioPanel extends StatelessWidget {
  const ScenarioPanel({super.key, required this.groups});

  final List<ScenarioGroup> groups;

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        for (final g in groups)
          Card(
            margin: const EdgeInsets.fromLTRB(10, 6, 10, 6),
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(12),
              side: BorderSide(
                color: g.isAnti ? Colors.red.shade300 : Colors.transparent,
                width: g.isAnti ? 1.5 : 0,
              ),
            ),
            child: Padding(
              padding: const EdgeInsets.fromLTRB(12, 10, 12, 12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Icon(g.icon, size: 20, color: g.isAnti ? Colors.red.shade700 : Theme.of(context).colorScheme.primary),
                      const SizedBox(width: 6),
                      Text(
                        g.title,
                        style: TextStyle(
                          fontSize: 16,
                          fontWeight: FontWeight.bold,
                          color: g.isAnti ? Colors.red.shade700 : null,
                        ),
                      ),
                    ],
                  ),
                  if (g.subtitle != null)
                    Padding(
                      padding: const EdgeInsets.only(top: 4, bottom: 8),
                      child: Text(g.subtitle!, style: TextStyle(fontSize: 12, color: Theme.of(context).hintColor)),
                    ),
                  Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [
                      for (final item in g.actions)
                        item.highlight
                            ? FilledButton.tonal(
                                onPressed: item.run,
                                style: FilledButton.styleFrom(
                                  padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                                  minimumSize: Size.zero,
                                  tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                                ),
                                child: Text(item.label, style: const TextStyle(fontSize: 12.5)),
                              )
                            : OutlinedButton(
                                onPressed: item.run,
                                style: OutlinedButton.styleFrom(
                                  padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                                  minimumSize: Size.zero,
                                  tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                                ),
                                child: Text(item.label, style: const TextStyle(fontSize: 12.5)),
                              ),
                    ],
                  ),
                ],
              ),
            ),
          ),
      ],
    );
  }
}
