#!/usr/bin/env bash
set -euo pipefail

# Builds:
#   1) backend/mobile -> android/app/libs/easystock.aar (arm64-v8a, 16KB page aligned)
#   2) frontend/dist  -> android/app/src/main/assets/web/ (mobile hybrid bundle)
#
# Prerequisites:
#   - Go 1.24+ & gomobile (`go install golang.org/x/mobile/cmd/gomobile@latest && gomobile init`)
#   - Android SDK + NDK r27+ (`ANDROID_HOME` / `ANDROID_NDK_HOME`)
#   - JDK 17+ (`JAVA_HOME`)
#   - Node.js 20+

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
AAR_OUT="$ROOT_DIR/android/app/libs/easystock.aar"
WEB_ASSETS_OUT="$ROOT_DIR/android/app/src/main/assets/web"
ANDROID_API="${ANDROID_API:-26}"
TARGETS="${ANDROID_GOMOBILE_TARGETS:-android/arm64}"

echo "==> [1/2] Building frontend mobile hybrid assets..."
(
  cd "$ROOT_DIR/frontend"
  npm run build
)
rm -rf "$WEB_ASSETS_OUT"
mkdir -p "$WEB_ASSETS_OUT"
cp -R "$ROOT_DIR/frontend/dist/." "$WEB_ASSETS_OUT/"
echo "    Copied web assets to $WEB_ASSETS_OUT"

echo "==> [2/2] Building Go mobile AAR ($TARGETS, API $ANDROID_API)..."
if ! command -v gomobile >/dev/null 2>&1; then
  echo "ERROR: gomobile not found in PATH." >&2
  echo "Install with:" >&2
  echo "  go install golang.org/x/mobile/cmd/gomobile@latest" >&2
  echo "  go install golang.org/x/mobile/cmd/gobind@latest" >&2
  echo "  gomobile init" >&2
  exit 1
fi

mkdir -p "$(dirname "$AAR_OUT")"
(
  cd "$ROOT_DIR/backend"
  # 16KB ELF alignment required by Android 15+ and Google Play.
  export CGO_LDFLAGS="${CGO_LDFLAGS:-} -Wl,-z,max-page-size=16384"
  gomobile bind \
    -target="$TARGETS" \
    -androidapi="$ANDROID_API" \
    -javapkg="org.easystock" \
    -ldflags="-s -w" \
    -o "$AAR_OUT" \
    ./mobile
)

ls -lh "$AAR_OUT"
echo "==> Done! Open $ROOT_DIR/android in Android Studio or run Gradle assembleDebug."
