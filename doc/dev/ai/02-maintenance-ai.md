# 维护指南（面向 AI 代理）

## 1. 修改任务的标准动作序列

1. 先读根 `AGENTS.md` 与 `doc/dev/ai/contracts.md` 相关小节，确认改动涉及的契约条款。
2. 列同步清单并逐一执行（缺一项就算未完成）：
   - 服务端 handler / gRPC / WS 实现（`src/server/`）
   - `/api/v1/scenarios` 场景目录条目（新增端点时）
   - `test/` 黑盒测试（新功能必须加测试断言正向与主要负向，如鉴权 401、签名 403、无客户端证书 mTLS 失败）
   - H5（`src/server/web/`）、原生 Android、Flutter（涉及通用能力/新场景对照时三端都加按钮）
   - `src/shared/certs` 或常量（若改证书）→ 记得重新生成 `client.p12` 并同步 Android `res/raw` 与源码 PEM、Flutter `lib/certs.dart`
3. 实跑验证（**禁止未跑就声称通过**）：
   - `make test`（gofmt、go vet、go test、外部黑盒测试、行数 ≤500 门禁）
   - 涉及哪个客户端就跑哪个客户端的构建/analyze/test
   - 检查自己启动的测试服务端已停止（核对端口释放）

## 2. 本机环境坑备忘

- 系统默认 `java` 是 JDK 1.8，Gradle 9.3.1 跑不起来 → 必须 `export JAVA_HOME=/usr/lib/jvm/java-21-openjdk-amd64`。
- `GRADLE_USER_HOME=/home/wgh/dev_env/android/gradle` 已缓存 `gradle-9.3.1-all`；wrapper `distributionUrl` 不要改成其他版本（否则重新下载可能慢或失败）。
- 纯 Kotlin Android 模块 `gradle.properties` 必须保留 `android.builtInKotlin=false` 与 `android.newDsl=false`，否则 AGP 9.1 内置 Kotlin 冲突。
- Flutter 用 `/home/wgh/dev_env/flutter/flutter/bin/flutter`；拉包用 `PUB_HOSTED_URL=https://pub.flutter-io.cn`；`pubspec.lock` 已 gitignore。
- `protoc` 在 `/home/wgh/dev_env/protoc/bin`，`protoc-gen-go`/`protoc-gen-go-grpc` 在 `/home/wgh/dev_env/go/go_path/bin`（`make proto` 已封装 PATH）。

## 3. 行数超限时的拆分原则

- 不通过压行、删空行、把代码挤成单行来「伪拆分」，而是按职责拆文件/函数。
- Go 按 handler 域拆文件（如 `basic.go`、`auth.go`、`stream.go`、`anti.go`），单文件超 400 行即可考虑拆。
- Kotlin / Dart UI 把「构建按钮分组的辅助函数」与「发请求与 SSL/TrustManager 构造逻辑」拆到不同类文件。

## 4. Git 与外部协作约束

- 未经用户明确指令不 commit、不 push、不打 tag、不创建远程 GitHub 仓库。
- 若未来推 GitHub 公开仓：提交前先扫描无个人敏感信息（局域网 IP 在文档/测试示例中属正常测试示例），确认 license 为 AGPL-3.0 与 `DISCLAIMER.md`/`DISCLAIMER.en.md` 完整。
