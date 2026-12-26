import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

class LogEntry {
  LogEntry({required this.time, required this.status, required this.message});

  final DateTime time;
  final String status;
  final String message;

  String get timeLabel {
    String two(int v) => v.toString().padLeft(2, '0');
    return '${two(time.hour)}:${two(time.minute)}:${two(time.second)}.${time.millisecond.toString().padLeft(3, '0')}';
  }
}

class LogPanel extends StatelessWidget {
  const LogPanel({
    super.key,
    required this.logs,
    required this.onClear,
    required this.scrollController,
  });

  final List<LogEntry> logs;
  final VoidCallback onClear;
  final ScrollController scrollController;

  Color _statusColor(BuildContext context, String status) {
    if (status.startsWith('2') || status == 'SSE' || status.startsWith('SSE#')) return Colors.green.shade700;
    if (status.startsWith('3')) return Colors.blue.shade700;
    if (status.startsWith('4') || status.startsWith('5')) return Colors.orange.shade800;
    if (status.contains('失败') || status.contains('ERR') || status.contains('TLS')) return Colors.red.shade700;
    if (status.startsWith('WS') || status.startsWith('chunk')) return Colors.teal.shade700;
    return Theme.of(context).colorScheme.primary;
  }

  @override
  Widget build(BuildContext context) {
    return Card(
      margin: const EdgeInsets.fromLTRB(10, 4, 10, 8),
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 4, 4, 0),
            child: Row(
              children: [
                Text('运行日志 (${logs.length})', style: const TextStyle(fontWeight: FontWeight.bold)),
                const Spacer(),
                TextButton.icon(
                  onPressed: logs.isEmpty
                      ? null
                      : () {
                          Clipboard.setData(ClipboardData(
                            text: logs.map((e) => '[${e.timeLabel}] [${e.status}] ${e.message}').join('\n\n'),
                          ));
                          ScaffoldMessenger.of(context).showSnackBar(
                            const SnackBar(content: Text('日志已复制到剪贴板'), duration: Duration(seconds: 1)),
                          );
                        },
                  icon: const Icon(Icons.copy, size: 16),
                  label: const Text('复制'),
                ),
                TextButton.icon(
                  onPressed: onClear,
                  icon: const Icon(Icons.delete_outline, size: 18),
                  label: const Text('清空日志'),
                ),
              ],
            ),
          ),
          const Divider(height: 1),
          Expanded(
            child: logs.isEmpty
                ? const Center(child: Text('暂无日志，点击上方场景按钮开始测试', style: TextStyle(color: Colors.grey)))
                : ListView.builder(
                    controller: scrollController,
                    padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
                    itemCount: logs.length,
                    itemBuilder: (context, index) {
                      final item = logs[index];
                      return Padding(
                        padding: const EdgeInsets.symmetric(vertical: 3),
                        child: SelectableText(
                          '[${item.timeLabel}] [${item.status}] ${item.message}',
                          style: TextStyle(
                            fontFamily: 'monospace',
                            fontSize: 11.5,
                            height: 1.35,
                            color: _statusColor(context, item.status),
                          ),
                        ),
                      );
                    },
                    reverse: false,
                  ),
          ),
        ],
      ),
    );
  }
}
