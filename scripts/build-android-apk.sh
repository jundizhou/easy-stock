#!/usr/bin/env bash
set -euo pipefail

# One-command build for easy-stock Android Debug APK (arm64-v8a).
# Automatically detects JDK 17, Android SDK, NDK r27, gomobile, and Gradle.

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

if [ -z "${JAVA_HOME:-}" ] && [ -d "$HOME/Library/Java/JavaVirtualMachines/corretto-17.0.9/Contents/Home" ]; then
  export JAVA_HOME="$HOME/Library/Java/JavaVirtualMachines/corretto-17.0.9/Contents/Home"
fi
export ANDROID_HOME="${ANDROID_HOME:-$HOME/Library/Android/sdk}"
if [ -z "${ANDROID_NDK_HOME:-}" ] && [ -d "$ANDROID_HOME/ndk/27.2.12479018" ]; then
  export ANDROID_NDK_HOME="$ANDROID_HOME/ndk/27.2.12479018"
fi
export PATH="$ANDROID_HOME/cmdline-tools/latest/bin:$ANDROID_HOME/platform-tools:$(go env GOPATH)/bin:$PATH"

bash "$ROOT_DIR/scripts/build-android-backend.sh"

GRADLE_BIN="${GRADLE_BIN:-$ROOT_DIR/android/gradlew}"
if [ ! -x "$GRADLE_BIN" ]; then
  GRADLE_BIN="$HOME/.gradle/tools/gradle-8.11.1/bin/gradle"
fi

(
  cd "$ROOT_DIR/android"
  "$GRADLE_BIN" assembleDebug --no-daemon
)

APK="$ROOT_DIR/android/app/build/outputs/apk/debug/app-debug.apk"
ls -lh "$APK"
shasum -a 256 "$APK"
if command -v adb >/dev/null 2>&1 && adb devices | awk 'NR>1 && $2=="device" {found=1} END {exit !found}'; then
  echo "==> Detected connected Android device, installing APK..."
  adb install -r "$APK"
  adb shell am start -n org.easystock.android.debug/org.easystock.android.MainActivity
else
  echo "==> No USB/wireless Android device attached. Connect a device and run:"
  echo "    adb install -r \"$APK\""
fi
