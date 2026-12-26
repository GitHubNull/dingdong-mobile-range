import 'package:dd_mobile_range/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets('首页渲染标题、核心分组与配置展开项', (tester) async {
    await tester.pumpWidget(const RangeApp());
    await tester.pumpAndSettle();

    expect(find.text('叮咚靶场-Flutter'), findsOneWidget);
    expect(find.text('断开长连接/WS'), findsOneWidget);
    expect(find.text('基础 HTTP'), findsOneWidget);

    // 展开顶部配置区，验证默认 Host 与代理提示。
    await tester.tap(find.text('服务器与抓包策略配置'));
    await tester.pumpAndSettle();
    expect(find.text('10.0.2.2'), findsWidgets);
    expect(find.textContaining('Dart HttpClient 默认直连'), findsOneWidget);

    // 滚到下方分组标题。
    await tester.scrollUntilVisible(
      find.text('反抓包对抗'),
      300,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
    expect(find.text('反抓包对抗'), findsOneWidget);
  });
}
