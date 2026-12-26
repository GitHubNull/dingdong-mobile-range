.PHONY: help dev build-server build-android build-flutter test certs proto clean

help:
	@echo "常用目标："
	@echo "  make dev            启动靶场服务端（HTTP:18081 / HTTPS:18443 / mTLS:18444）"
	@echo "  make build-server   构建 Linux/Windows/macOS 服务端到 tmp/build/"
	@echo "  make build-android  构建原生 Android 与 WebView 套壳 debug APK"
	@echo "  make build-flutter  构建 Flutter debug APK（含 analyze + test）"
	@echo "  make test           运行服务端单测 + test/ 外部黑盒测试 + 行数门禁"
	@echo "  make certs          重新生成 CA/服务端/客户端证书（注意同步客户端内嵌 CA）"
	@echo "  make proto          重新生成 gRPC protobuf 代码"

dev:
	./scripts/dev.sh

build-server:
	./scripts/build-server.sh

build-android:
	./scripts/build-android.sh

build-flutter:
	./scripts/build-flutter.sh

test:
	./scripts/test.sh

certs:
	./scripts/gen-certs.sh $(ARGS)

proto:
	./scripts/proto-gen.sh
