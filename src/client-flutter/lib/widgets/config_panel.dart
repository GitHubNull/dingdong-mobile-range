import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../services/range_client.dart';

class ConfigPanel extends StatefulWidget {
  const ConfigPanel({
    super.key,
    required this.config,
    required this.onChanged,
    required this.onPinSpkiSelected,
  });

  final RangeConfig config;
  final VoidCallback onChanged;
  final VoidCallback onPinSpkiSelected;

  @override
  State<ConfigPanel> createState() => _ConfigPanelState();
}

class _ConfigPanelState extends State<ConfigPanel> {
  late final TextEditingController _hostCtrl;
  late final TextEditingController _httpPortCtrl;
  late final TextEditingController _httpsPortCtrl;
  late final TextEditingController _mtlsPortCtrl;
  late final TextEditingController _proxyHostCtrl;
  late final TextEditingController _proxyPortCtrl;

  @override
  void initState() {
    super.initState();
    final c = widget.config;
    _hostCtrl = TextEditingController(text: c.host);
    _httpPortCtrl = TextEditingController(text: '${c.httpPort}');
    _httpsPortCtrl = TextEditingController(text: '${c.httpsPort}');
    _mtlsPortCtrl = TextEditingController(text: '${c.mtlsPort}');
    _proxyHostCtrl = TextEditingController(text: c.proxyHost);
    _proxyPortCtrl = TextEditingController(text: '${c.proxyPort}');
  }

  @override
  void dispose() {
    _hostCtrl.dispose();
    _httpPortCtrl.dispose();
    _httpsPortCtrl.dispose();
    _mtlsPortCtrl.dispose();
    _proxyHostCtrl.dispose();
    _proxyPortCtrl.dispose();
    super.dispose();
  }

  void _sync() {
    final c = widget.config;
    c.host = _hostCtrl.text.trim();
    c.httpPort = int.tryParse(_httpPortCtrl.text.trim()) ?? 18081;
    c.httpsPort = int.tryParse(_httpsPortCtrl.text.trim()) ?? 18443;
    c.mtlsPort = int.tryParse(_mtlsPortCtrl.text.trim()) ?? 18444;
    c.proxyHost = _proxyHostCtrl.text.trim();
    c.proxyPort = int.tryParse(_proxyPortCtrl.text.trim()) ?? 8080;
    widget.onChanged();
  }

  InputDecoration _dec(String label, String hint) => InputDecoration(
        labelText: label,
        hintText: hint,
        isDense: true,
        border: const OutlineInputBorder(),
      );

  @override
  Widget build(BuildContext context) {
    final c = widget.config;
    final theme = Theme.of(context);
    return Card(
      margin: const EdgeInsets.fromLTRB(10, 8, 10, 4),
      child: ExpansionTile(
        leading: const Icon(Icons.settings_ethernet),
        title: const Text('服务器与抓包策略配置', style: TextStyle(fontWeight: FontWeight.bold)),
        subtitle: Text(
          '${c.host}:${c.httpPort} · 代理=${c.proxyPolicy.name} · 证书=${c.trustPolicy.name}',
          style: TextStyle(fontSize: 12, color: theme.colorScheme.primary),
        ),
        childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
        children: [
          Align(
            alignment: Alignment.centerLeft,
            child: Text('真机请把 Host 改为电脑局域网 IP；模拟器默认 10.0.2.2。',
                style: TextStyle(fontSize: 12, color: theme.hintColor)),
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              SizedBox(
                width: 200,
                child: TextField(
                  controller: _hostCtrl,
                  onChanged: (_) => _sync(),
                  decoration: _dec('Host', '10.0.2.2'),
                ),
              ),
              SizedBox(
                width: 110,
                child: TextField(
                  controller: _httpPortCtrl,
                  keyboardType: TextInputType.number,
                  inputFormatters: [FilteringTextInputFormatter.digitsOnly],
                  onChanged: (_) => _sync(),
                  decoration: _dec('HTTP 端口', '18081'),
                ),
              ),
              SizedBox(
                width: 110,
                child: TextField(
                  controller: _httpsPortCtrl,
                  keyboardType: TextInputType.number,
                  inputFormatters: [FilteringTextInputFormatter.digitsOnly],
                  onChanged: (_) => _sync(),
                  decoration: _dec('HTTPS 端口', '18443'),
                ),
              ),
              SizedBox(
                width: 110,
                child: TextField(
                  controller: _mtlsPortCtrl,
                  keyboardType: TextInputType.number,
                  inputFormatters: [FilteringTextInputFormatter.digitsOnly],
                  onChanged: (_) => _sync(),
                  decoration: _dec('mTLS 端口', '18444'),
                ),
              ),
            ],
          ),
          const Divider(height: 24),
          Align(
            alignment: Alignment.centerLeft,
            child: Text('代理策略（每次请求即时生效）', style: theme.textTheme.titleSmall),
          ),
          const SizedBox(height: 8),
          SegmentedButton<ProxyPolicy>(
            segments: const [
              ButtonSegment(value: ProxyPolicy.system, label: Text('system 默认')),
              ButtonSegment(value: ProxyPolicy.direct, label: Text('direct 强制直连')),
              ButtonSegment(value: ProxyPolicy.custom, label: Text('custom 指定代理')),
            ],
            selected: {c.proxyPolicy},
            showSelectedIcon: false,
            onSelectionChanged: (s) {
              c.proxyPolicy = s.first;
              _sync();
            },
          ),
          const SizedBox(height: 6),
          Align(
            alignment: Alignment.centerLeft,
            child: Text(
              c.proxyPolicy == ProxyPolicy.system
                  ? '提示：Dart HttpClient 默认直连，不自动跟随 Wi-Fi 代理——典型抓包坑（system 不设置 findProxy）。'
                  : c.proxyPolicy == ProxyPolicy.direct
                      ? 'findProxy = (_) => DIRECT：显式绕过任何代理。'
                      : 'findProxy = (_) => PROXY ${c.proxyHost}:${c.proxyPort}：显式走叮咚监听端口。',
              style: TextStyle(
                fontSize: 12,
                color: c.proxyPolicy == ProxyPolicy.system ? Colors.orange.shade800 : theme.hintColor,
              ),
            ),
          ),
          if (c.proxyPolicy == ProxyPolicy.custom) ...[
            const SizedBox(height: 8),
            Wrap(
              spacing: 8,
              children: [
                SizedBox(
                  width: 200,
                  child: TextField(
                    controller: _proxyHostCtrl,
                    onChanged: (_) => _sync(),
                    decoration: _dec('代理 Host（默认同服务 Host）', '10.0.2.2'),
                  ),
                ),
                SizedBox(
                  width: 120,
                  child: TextField(
                    controller: _proxyPortCtrl,
                    keyboardType: TextInputType.number,
                    inputFormatters: [FilteringTextInputFormatter.digitsOnly],
                    onChanged: (_) => _sync(),
                    decoration: _dec('代理 Port', '8080'),
                  ),
                ),
              ],
            ),
          ],
          const Divider(height: 24),
          Align(
            alignment: Alignment.centerLeft,
            child: Text('证书信任策略（HTTPS / WSS）', style: theme.textTheme.titleSmall),
          ),
          const SizedBox(height: 8),
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: SegmentedButton<TrustPolicy>(
              segments: const [
                ButtonSegment(value: TrustPolicy.system, label: Text('system')),
                ButtonSegment(value: TrustPolicy.userCa, label: Text('user_ca')),
                ButtonSegment(value: TrustPolicy.pinCa, label: Text('pin_ca')),
                ButtonSegment(value: TrustPolicy.pinSpki, label: Text('pin_spki')),
                ButtonSegment(value: TrustPolicy.insecure, label: Text('insecure')),
              ],
              selected: {c.trustPolicy},
              showSelectedIcon: false,
              onSelectionChanged: (s) {
                final next = s.first;
                if (next == TrustPolicy.pinSpki) {
                  widget.onPinSpkiSelected();
                  // pin_spki 并入 pin_ca 执行，但 UI 保留选中状态说明。
                  c.trustPolicy = TrustPolicy.pinSpki;
                } else {
                  c.trustPolicy = next;
                }
                _sync();
              },
            ),
          ),
          const SizedBox(height: 6),
          Align(
            alignment: Alignment.centerLeft,
            child: Text(
              switch (c.trustPolicy) {
                TrustPolicy.system => '默认 HttpClient() 不带自定义 SecurityContext，走系统默认信任库。',
                TrustPolicy.userCa =>
                  'dart:io 在 Android 上由系统安全上下文决定用户 CA 是否可信（Android 7+ 应用默认不信用户 CA）；若握手失败可切 insecure 或 pin_ca。',
                TrustPolicy.pinCa => 'SecurityContext(withTrustedRoots: false) 仅加载内嵌 ca.crt，可拦截非本 CA 的 MITM。',
                TrustPolicy.pinSpki => '说明：Dart IO 原生不直接支持 SPKI pin，已并入 pin_ca（仅信内嵌靶场 CA）模拟证书绑定。',
                TrustPolicy.insecure => '警告：badCertificateCallback 恒返回 true，忽略所有证书错误，仅限靶场测试使用！',
              },
              style: TextStyle(
                fontSize: 12,
                color: c.trustPolicy == TrustPolicy.insecure ? Colors.red.shade700 : theme.hintColor,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
