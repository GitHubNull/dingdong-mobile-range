# AGENTS.md

本文件是在本仓库工作的 AI 编码代理的权威工作约束。
事实优先级：**代码 > `doc/dev/ai/contracts.md`（接口契约）> 本文件 > `doc/` 其余文档 > `README.md`**。
发现代码与契约不一致时，先核对是否为有意修改：有意修改则同步契约与全部受影响端及测试；非有意缺陷则修复代码。

## 1. 项目定位与安全红线

- **定位**：为「叮咚（Dingdong）」等 HTTP(S) 代理抓包工具提供「服务端 + 多技术栈移动客户端」组合的抓包能力与缺陷测试靶场。
  重点在**场景覆盖与抓包对照开关**，不在业务功能大而全。
- **合法边界**：仅供本机与已获授权的测试目标使用，不内置任何针对第三方未授权系统的攻击代码。
- **公开测试材料**：`src/shared/certs/` 与客户端内置 CA/密钥/口令（`range123`、Basic `admin/range123`、Bearer `test-range-token`、API Key `range-key-123`、签名盐 `|dd-salt`）均为公开测试常量，**严禁替换为真实凭据，也严禁在文档中把它们描述成秘密**。
- **离线自包含**：H5 页面与 Go 二进制不得依赖外部 CDN/在线字体/遥测；Go 依赖走 `vendor/`（`go build -mod=vendor`）。
- **人类与 AI 文档分层**：`doc/` 下 `usage/`（使用）与 `dev/`（开发维护）分开，且各自分 `human/`（面向人类，由简入繁）与 `ai/`（面向 AI，契约/速查）子目录。新增文档须归入对应子目录。

## 2. 目录结构与硬约束

```
src/
  server/                  # Go 服务端（module dingdong-mobile-range/server）
  client-native-android/   # 原生 Android（Kotlin + OkHttp，applicationId com.dingdong.range.nativeapp）
  client-native-ios/       # iOS 原生预留骨架（SPM Package.swift + Sources/DDRangeCore + Tests/DDRangeCoreTests）
  client-webview-android/  # H5 套壳（原生 WebView，applicationId com.dingdong.range.webview）
  client-flutter/          # Flutter（project dd_mobile_range，纯 dart:io 网络层，含 android/ios 目录）
  shared/certs/            # 共享测试证书与 pin
doc/  scripts/  test/  tmp/
```

1. **所有源码必须放在 `src/` 下**（含证书生成器 `src/server/cmd/certgen` 等工具代码）；`scripts/` 只放 `.sh` 等薄壳脚本，不堆业务源码。
2. 单文件 **≤500 行**（`vendor/`、`*.pb.go`、锁文件等生成文件除外），超限必须拆分，不豁免。
3. `tmp/` 是唯一临时产物/日志/测试二进制目录，已 gitignore；禁止把 APK、`*.log`、临时二进制散落到其他目录或提交进 git。
4. 未经用户确认不得变更顶层目录结构（`src/`、`doc/`、`tmp/`、`scripts/`、`test/`）。

## 3. 接口契约同步（最高优先级）

唯一接口契约：`doc/dev/ai/contracts.md`。以下任一处改动都必须核对并同步**全部相关方**：
1. `src/server/` 服务端实现与单测；
2. `test/` 外部黑盒测试（直接启动二进制在真实端口验证）；
3. 三个客户端（`client-native-android`、`client-webview-android` 的 H5 或原生对比按钮、`client-flutter`）与 iOS 骨架接口；
4. `src/server/web/` H5 页面；
5. 文档中的接口路径、参数、端口、默认口令/pin 说明。

高频易漏点：
- 新增端点后记得加进服务端 `GET /api/v1/scenarios` 目录响应。
- 修改签名盐或口令时，原生 Kotlin、Flutter Dart、Go 测试、文档四处同步。

## 4. 本机工具链环境

构建命令需显式 export（用户默认 PATH 的 java 是 1.8）：
```bash
export PATH="/home/wgh/dev_env/go/go/bin:$PATH"
export JAVA_HOME=/usr/lib/jvm/java-21-openjdk-amd64
export PATH="$JAVA_HOME/bin:$PATH"
export GRADLE_USER_HOME="${GRADLE_USER_HOME:-/home/wgh/dev_env/android/gradle}"
export ANDROID_HOME="${ANDROID_HOME:-/home/wgh/dev_env/android/sdk}"
export PATH="/home/wgh/dev_env/flutter/flutter/bin:$PATH"
export PUB_HOSTED_URL="${PUB_HOSTED_URL:-https://pub.flutter-io.cn}"
```
- AGP `9.1.0`、Kotlin `2.4.0`、Gradle wrapper `9.3.1`（`GRADLE_USER_HOME` 已缓存）；纯 Kotlin 工程的 `gradle.properties` 必须保留 `android.builtInKotlin=false` 与 `android.newDsl=false`。
- 并行 Bash 调用中不要裸 `cd`（会互相切 CWD），用子 shell `(cd path && cmd)` 或绝对路径。
- 长时间 Gradle/Flutter 构建命令 timeout 设为 600000ms。

## 5. 验证门禁

改动后端/契约时至少跑：
```bash
make test            # gofmt/vet/go test + test/ 外部黑盒集成测试 + ≤500 行门禁
```
改动客户端时还需跑对应构建（不允许「未构建就汇报完成」）：
- `src/client-native-android`：`./gradlew :app:assembleDebug --no-daemon`
- `src/client-webview-android`：`./gradlew :app:assembleDebug --no-daemon`
- `src/client-flutter`：`flutter analyze`（零 issue）、`flutter test`、`flutter build apk --debug`

测试/冒烟时自行启动的服务端进程用完必须杀掉（按记录的真实 PID `kill`），确认 18081/18443/18444 或临时端口释放；禁止 `pkill -f` 自匹配误杀。

## 6. 文档与提交规范

- 默认中文注释克制（只在非显而易见约束处写一行短注释），代码默认不写解释性废话注释。
- 交互/确认类问题若需用户拍板，使用可交互选择工具（AskUserQuestion）一次问一个选择题，不甩一大段开放问题清单。
- 未经用户明确要求，不执行 `git commit` / `git push` / 打 tag / 发布 GitHub 仓库。

## 7. 文档索引

- 接口契约（AI 权威）：`doc/dev/ai/contracts.md`
- AI 架构速览：`doc/dev/ai/01-architecture.md`
- AI 维护指南：`doc/dev/ai/02-maintenance-ai.md`
- 人类使用教程：`doc/usage/human/01-快速开始.md`（后续 02、03）
- 人类开发维护教程：`doc/dev/human/01-架构与仓库导览.md`（后续 02、03、04）

## CI 构建与发版

仓库内置 GitHub Actions 发版流水线 [`.github/workflows/release.yml`](.github/workflows/release.yml)：

- 触发：推送语义化版本 tag（`v*`），tag 含 `-beta` 等预发布后缀时自动标记为 GitHub **Prerelease**；也可在 Actions 页手动 `workflow_dispatch` 指定已存在的 tag。
- 流程：先跑 `./scripts/test.sh`（Go 单测、黑盒集成测试、gofmt 与行数门禁），通过后并行构建：
  - Go 服务端五平台压缩包（`linux/amd64`、`linux/arm64`、`windows/amd64`、`darwin/amd64`、`darwin/arm64`），包内附 `src/shared/certs` 测试证书，解压后运行 `./range-server` 即可；
  - Native / WebView / Flutter 三个 Android `release` APK（arm64）。
- APK 签名：仓库配置 `ANDROID_KEYSTORE_BASE64` / `ANDROID_KEYSTORE_PASSWORD` / `ANDROID_KEY_PASSWORD` / `ANDROID_KEY_ALIAS` 四个 Secrets 时用正式 keystore 签名（Gradle 读取各工程根目录 `key.properties`，未配置 Secrets 时自动回落 debug 签名，方便本地直接运行）。`key.properties` 与 `*.keystore` 已被 `.gitignore` 忽略，严禁提交。
- 版本注入：CI 以 tag 注入 APK `versionName`（Flutter 同时注入 `--build-name` 与 run_number `build-number`），无需手改各客户端默认版本号；产物末尾生成 `SHA256SUMS` 并发布到 GitHub Release。
