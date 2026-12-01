#!/bin/bash
# Double-click in Finder, or run ./build-macos.command from a terminal.
set -euo pipefail

cd "$(dirname "$0")"
PROJECT_DIR="$PWD"
export PATH="$HOME/.gobrew/current/bin:$HOME/.bun/bin:/opt/homebrew/bin:/usr/local/bin:$PATH"
export GOTOOLCHAIN=local
export CGO_ENABLED=0

if [[ "$(uname -s)" != Darwin ]]; then
  echo "This script requires macOS (lipo, codesign and ditto)." >&2
  exit 1
fi
for tool in go node lipo codesign ditto xcrun; do
  command -v "$tool" >/dev/null || { echo "Missing tool: $tool" >&2; exit 1; }
done
xcrun --find vtool >/dev/null

mkdir -p build/logs build/packages
LOG_PATH="$PROJECT_DIR/build/logs/build-macos-$(date +%Y%m%d-%H%M%S).log"
exec > >(tee "$LOG_PATH") 2>&1
trap 'status=$?; if (( status != 0 )); then echo "Build failed. See: $LOG_PATH" >&2; fi' EXIT

echo "Project: $PROJECT_DIR"
go version
echo "Compatibility target: macOS 12.0 (requires Intel macOS 12 acceptance testing)."

# Bun 1.4+ reads the repository's v2 lockfile. Keep any fallback installation local.
BUN_BIN="${BUN_BIN:-$(command -v bun || true)}"
if [[ -z "$BUN_BIN" ]] || ! "$BUN_BIN" -e 'const [major, minor] = Bun.version.split(".").map(Number); process.exit(major > 1 || (major === 1 && minor >= 4) ? 0 : 1)' >/dev/null 2>&1; then
  command -v npm >/dev/null || { echo "Bun 1.4+ or npm is required." >&2; exit 1; }
  BUN_BIN="$PROJECT_DIR/build/.tools/node_modules/.bin/bun"
  if [[ ! -x "$BUN_BIN" ]] || ! "$BUN_BIN" -e 'const [major, minor] = Bun.version.split(".").map(Number); process.exit(major > 1 || (major === 1 && minor >= 4) ? 0 : 1)' >/dev/null 2>&1; then
    npm install --prefix "$PROJECT_DIR/build/.tools" --no-save --package-lock=false bun@1.4.5
  fi
fi
export PATH="$(dirname "$BUN_BIN"):$PATH"
echo "Bun: $("$BUN_BIN" --version)"
"$BUN_BIN" install --frozen-lockfile

# Refuse to replace a running bundle; let the user save any pending edits first.
PROCESS_LIST="$(/bin/ps -axo pid=,comm=)"
while read -r pid executable; do
  case "$executable" in
    "$PROJECT_DIR/build/darwin-arm64/MyGotion.app/Contents/MacOS/MyGotion"|"$PROJECT_DIR/build/darwin-universal/MyGotion.app/Contents/MacOS/MyGotion")
      echo "Application is running (PID $pid). Save your work and quit it before rebuilding." >&2
      exit 1
      ;;
  esac
done <<< "$PROCESS_LIST"

for target in arm64 universal; do
  echo "Building darwin/$target ..."
  # This override applies only to Darwin builds, after MyGo's own linker flags.
  MYGO_LDFLAGS="${MYGO_LDFLAGS:--macos=12.0.0}" \
    "$BUN_BIN" run build -platform "darwin/$target" -skip-dmg
  APP_PATH="$PROJECT_DIR/build/darwin-$target/MyGotion.app"
  BIN_PATH="$APP_PATH/Contents/MacOS/MyGotion"
  ARCHS="$(lipo -archs "$BIN_PATH")"
  if [[ "$target" == arm64 ]]; then
    [[ "$ARCHS" == arm64 ]] || { echo "Unexpected architectures: $ARCHS" >&2; exit 1; }
  else
    [[ "$ARCHS" == "arm64 x86_64" || "$ARCHS" == "x86_64 arm64" ]] || { echo "Unexpected architectures: $ARCHS" >&2; exit 1; }
  fi
  [[ -x "$BIN_PATH" ]] || { echo "App executable is not executable: $BIN_PATH" >&2; exit 1; }
  codesign --verify --deep --strict --all-architectures "$APP_PATH"
  MIN_OS="$(/usr/libexec/PlistBuddy -c 'Print :LSMinimumSystemVersion' "$APP_PATH/Contents/Info.plist")"
  [[ "$MIN_OS" == 12.0 ]] || { echo "Unexpected minimum macOS: $MIN_OS" >&2; exit 1; }
  for arch in $ARCHS; do
    BUILD_INFO="$(xcrun vtool -arch "$arch" -show-build "$BIN_PATH")"
    ACTUAL_MIN="$(awk '$1 == "minos" { print $2 }' <<< "$BUILD_INFO")"
    [[ "$ACTUAL_MIN" == 12.0 || "$ACTUAL_MIN" == 12.0.0 ]] || { echo "Unexpected $arch Mach-O minos: $ACTUAL_MIN" >&2; exit 1; }
    echo "Verified $arch Mach-O minos: $ACTUAL_MIN"
  done
  PACKAGE_PATH="$PROJECT_DIR/build/packages/MyGotion-macos-$target.zip"
  ditto -c -k --sequesterRsrc --keepParent "$APP_PATH" "$PACKAGE_PATH"
  echo "Verified: $ARCHS; macOS $MIN_OS+"
  echo "App: $APP_PATH"
  echo "Package: $PACKAGE_PATH"
done

echo "Both builds completed. Log: $LOG_PATH"
