import 'package:flutter/material.dart';

import 'pages/range_home_page.dart';

void main() {
  runApp(const RangeApp());
}

class RangeApp extends StatelessWidget {
  const RangeApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: '叮咚靶场-Flutter',
      debugShowCheckedModeBanner: false,
      theme: ThemeData(
        useMaterial3: true,
        colorScheme: ColorScheme.fromSeed(seedColor: const Color(0xFF1565C0)),
      ),
      home: const RangeHomePage(),
    );
  }
}
