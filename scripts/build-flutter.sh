#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [ -d /home/wgh/dev_env/flutter/flutter/bin ]; then export PATH="/home/wgh/dev_env/flutter/flutter/bin:$PATH"; fi
export JAVA_HOME="${JAVA_HOME_OVERRIDE:-${JAVA_HOME:-/usr/lib/jvm/java-21-openjdk-amd64}}"
export PATH="$JAVA_HOME/bin:$PATH"
export GRADLE_USER_HOME="${GRADLE_USER_HOME:-/home/wgh/dev_env/android/gradle}"
export ANDROID_HOME="${ANDROID_HOME:-/home/wgh/dev_env/android/sdk}"
export PUB_HOSTED_URL="${PUB_HOSTED_URL:-https://pub.flutter-io.cn}"
mkdir -p "$REPO_ROOT/tmp/build"

(cd "$REPO_ROOT/src/client-flutter" && \
  flutter pub get && \
  flutter analyze && \
  flutter test && \
  flutter build apk --debug)
cp "$REPO_ROOT/src/client-flutter/build/app/outputs/flutter-apk/app-debug.apk" "$REPO_ROOT/tmp/build/flutter-debug.apk"

echo "Flutter APK 已输出到 $REPO_ROOT/tmp/build/flutter-debug.apk"
