# Changelog

格式基于 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循语义化版本。

## [0.1.0] - 2026-12-26

### Added

- Go 靶场服务端（`src/server`，HTTP/h2c `:18081`、HTTPS `:18443`、mTLS `:18444`）：基础 HTTP(S)/JSON/表单/上传下载/gzip/deflate/大响应/慢响应/重定向/Cookie/ETag/压缩流，SSE 与 WebSocket（Echo/心跳/Chat/子协议），反抓包对抗（代理痕迹检测、UA 过滤、签名头校验、SSL Pinning 场景），HTTP/2 与 gRPC 场景，Go 单测与 `test/` 外部黑盒集成测试。
- 三个 Android 客户端：原生 Kotlin OkHttp（`src/client-native-android`）、原生 WebView 套壳（`src/client-webview-android`，支持 SSL 错误开关、注入 fetch、OkHttp 对比）、Flutter（`src/client-flutter`）；iOS 原生预留目录与接口骨架（`src/client-native-ios`）。
- Native 客户端二进制预览对不可打印字节使用 `\xNN` 转义，避免 NUL 字符导致 Android `uiautomator` XML 解析失败。
- 移除三个 Android 工程 `gradle.properties` 中写死本机路径的 `org.gradle.java.home`，改由环境 `JAVA_HOME` 决定 JDK（修复 GitHub Actions runner 上找不到该路径导致 Gradle 启动失败）。
- CI 发版流水线 `.github/workflows/release.yml`：推送语义化 tag（含 `-beta` 等预览后缀自动标为 GitHub Prerelease）自动运行测试门禁，交叉编译五平台服务端压缩包并构建三个正式签名（或本地回落 debug）的 Android APK，生成 `SHA256SUMS` 并发布 GitHub Release。
