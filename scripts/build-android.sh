#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export JAVA_HOME="${JAVA_HOME_OVERRIDE:-${JAVA_HOME:-/usr/lib/jvm/java-21-openjdk-amd64}}"
export PATH="$JAVA_HOME/bin:$PATH"
export GRADLE_USER_HOME="${GRADLE_USER_HOME:-/home/wgh/dev_env/android/gradle}"
export ANDROID_HOME="${ANDROID_HOME:-/home/wgh/dev_env/android/sdk}"
mkdir -p "$REPO_ROOT/tmp/build"

(cd "$REPO_ROOT/src/client-native-android" && ./gradlew :app:assembleDebug --no-daemon)
cp "$REPO_ROOT/src/client-native-android/app/build/outputs/apk/debug/"*.apk "$REPO_ROOT/tmp/build/native-android-debug.apk"

(cd "$REPO_ROOT/src/client-webview-android" && ./gradlew :app:assembleDebug --no-daemon)
cp "$REPO_ROOT/src/client-webview-android/app/build/outputs/apk/debug/"*.apk "$REPO_ROOT/tmp/build/webview-android-debug.apk"

echo "Android APK 已输出到 $REPO_ROOT/tmp/build/"
