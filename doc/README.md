# 文档中心

本仓库文档按**读者（人类 / AI 代理）× 用途（使用 / 开发维护）**四个象限组织，且人类向教程按「由简入繁」编号阅读。

## 使用教程（怎么用这个靶场测抓包）

### 面向人类 `doc/usage/human/`
1. [01-快速开始](usage/human/01-快速开始.md)：启动服务端、构建安装 APK、配置手机/代理、发出第一条包
2. [02-场景与接口使用手册](usage/human/02-场景与接口使用手册.md)：HTTP/流式/WS/gRPC/H5 全场景说明与抓包观察点
3. [03-抓包对抗测试手册](usage/human/03-抓包对抗测试手册.md)：代理绕过、证书信任矩阵、证书绑定、WebView SSL、mTLS、重放签名对抗

### 面向 AI 代理 `doc/usage/ai/`
- [01-usage-ai-reference](usage/ai/01-usage-ai-reference.md)：AI 执行任务时的启动/造流命令、产物路径与抓包预期矩阵

## 开发维护教程（怎么改代码与维护仓库）

### 面向人类 `doc/dev/human/`
1. [01-架构与仓库导览](dev/human/01-架构与仓库导览.md)：设计动机、架构图、目录边界与关键取舍
2. [02-服务端开发指南](dev/human/02-服务端开发指南.md)：Go 代码布局、新增场景五步法、gRPC proto 重生成、H5 开发
3. [03-客户端开发指南](dev/human/03-客户端开发指南.md)：原生 Android、WebView 套壳、Flutter、iOS 预留骨架与未来实现路线
4. [04-测试构建与维护指南](dev/human/04-测试构建与维护指南.md)：测试分层、一键构建产物、证书轮换、维护纪律与已知非缺陷边界

### 面向 AI 代理 `doc/dev/ai/`
- [contracts](dev/ai/contracts.md)：**唯一权威接口契约**（端口、证书、全部 REST/WS/SSE/gRPC/H5 字段与客户端开关语义）
- [01-architecture](dev/ai/01-architecture.md)：模块边界、三端口分流与黑盒测试机制速览
- [02-maintenance-ai](dev/ai/02-maintenance-ai.md)：AI 修改标准动作序列、本机环境坑、拆分与 Git 约束

另见根目录：[AGENTS.md](../AGENTS.md)、[README.md](../README.md)、[DISCLAIMER.md](../DISCLAIMER.md)。
