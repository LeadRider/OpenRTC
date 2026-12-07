#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
OUT=${OUT:-"$ROOT_DIR/build/openrtc-mobile.aar"}
TARGETS=${TARGETS:-android/arm64}
ANDROID_API=${ANDROID_API:-21}
JAVA_PACKAGE=${JAVA_PACKAGE:-com.leadrider.openrtc}
GO_LDFLAGS=${GO_LDFLAGS:-"-checklinkname=0 -extldflags=-Wl,-z,max-page-size=16384"}

case "$OUT" in
	/*) ;;
	*) OUT="$(pwd)/$OUT" ;;
esac

GOBIN=$(go env GOPATH)/bin
if [[ -d "$GOBIN" ]]; then
	export PATH="$GOBIN:$PATH"
fi

if ! command -v gomobile >/dev/null 2>&1; then
	echo "gomobile is not installed; run: go install golang.org/x/mobile/cmd/gomobile@latest" >&2
	exit 1
fi

if ! command -v gobind >/dev/null 2>&1; then
	echo "gobind is not installed; run: go install golang.org/x/mobile/cmd/gobind@latest" >&2
	exit 1
fi

if [[ -z "${ANDROID_HOME:-}" ]]; then
	echo "ANDROID_HOME is required" >&2
	exit 1
fi

if [[ -z "${ANDROID_NDK_HOME:-}" ]]; then
	ANDROID_NDK_HOME=$(
		find "$ANDROID_HOME/ndk" -mindepth 1 -maxdepth 1 -type d 2>/dev/null |
			sort -V |
			tail -n 1
	)
	export ANDROID_NDK_HOME
fi

if [[ -z "${ANDROID_NDK_HOME:-}" ]]; then
	echo "ANDROID_NDK_HOME is required" >&2
	exit 1
fi

if ! command -v javac >/dev/null 2>&1; then
	echo "javac is required to verify the generated Java API" >&2
	exit 1
fi

if ! command -v unzip >/dev/null 2>&1; then
	echo "unzip is required to verify the generated Java API" >&2
	exit 1
fi

mkdir -p "$(dirname "$OUT")"

cd "$ROOT_DIR/core/go"
gomobile bind \
	-target "$TARGETS" \
	-androidapi "$ANDROID_API" \
	-javapkg "$JAVA_PACKAGE" \
	-ldflags="$GO_LDFLAGS" \
	-o "$OUT" \
	./mobileapi

TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT
unzip -q "$OUT" classes.jar -d "$TMP_DIR"

SMOKE_DIR="$TMP_DIR/smoke"
mkdir -p "$SMOKE_DIR/classes"
sed "s|com\\.leadrider\\.openrtc\\.mobileapi|$JAVA_PACKAGE.mobileapi|g" \
	"$ROOT_DIR/core/go/mobileapi/testdata/java/Smoke.java" >"$SMOKE_DIR/Smoke.java"
javac \
	-cp "$TMP_DIR/classes.jar" \
	-d "$SMOKE_DIR/classes" \
	"$SMOKE_DIR/Smoke.java"

echo "built $OUT ($TARGETS, API $ANDROID_API)"
echo "compiled Java smoke test"
