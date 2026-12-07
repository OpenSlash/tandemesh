#!/bin/sh
# Builds the HarmonyOS app's embedded Tailscale node from pkg/mobiletailnet:
#   apps/mobile/harmony/entry/libs/arm64-v8a/libtandemesh_tailnet.so
#
# Needs a Go toolchain with GOOS=openharmony, built from
# https://github.com/OpenSlash/openharmony-go, and the HarmonyOS native SDK
# from DevEco Studio.
#
#   OHOS_GOROOT=<openharmony-go> [OHOS_SDK=<native SDK>] scripts/build-ohos-tailnet.sh
set -eu
cd "$(dirname "$0")/.."
root=$PWD
mod=$root/apps/mobile/harmony/tailnet/go
out=$root/apps/mobile/harmony/entry/libs/arm64-v8a
: "${OHOS_GOROOT:?set OHOS_GOROOT to the openharmony-go toolchain}"
sdk=${OHOS_SDK:-/Applications/DevEco-Studio.app/Contents/sdk/default/openharmony/native}
[ -x "$sdk/llvm/bin/clang" ] || { echo "no clang in $sdk/llvm/bin; set OHOS_SDK" >&2; exit 2; }
go=$OHOS_GOROOT/bin/go
# local: the repository's go.mod would otherwise switch to a newer stock Go.
export PATH="$OHOS_GOROOT/bin:$PATH" GOROOT="$OHOS_GOROOT" GOENV=off GOTOOLCHAIN=local GOWORK=off GOFLAGS=-mod=mod
[ "$(GOOS=openharmony GOARCH=arm64 "$go" env GOOS 2>/dev/null)" = openharmony ] ||
  { echo "$go cannot build for GOOS=openharmony" >&2; exit 2; }

# Tailscale at the root module's version.
ts=$(sed -n 's/^[[:space:]]*tailscale\.com \(v[^ ]*\).*/\1/p' go.mod)
grep -q "^require tailscale.com $ts\$" "$mod/go.mod" ||
  { echo "update tailscale.com in $mod/go.mod to $ts" >&2; exit 1; }

# Our node, under this module's path (internal packages do not cross modules).
rm -rf "$mod/build" "$mod/internal"
mkdir -p "$mod/build" "$mod/internal/tailnet" "$mod/internal/mobiletailnet"
cp internal/tailnet/tailnet.go "$mod/internal/tailnet/"
sed 's#github.com/OpenSlash/tandemesh/internal/tailnet#github.com/OpenSlash/tandemesh/apps/mobile/harmony/tailnet/go/internal/tailnet#' \
  pkg/mobiletailnet/mobiletailnet.go > "$mod/internal/mobiletailnet/mobiletailnet.go"

cc() { printf '"%s" --target=aarch64-linux-ohos "--sysroot=%s"' "$sdk/llvm/bin/$1" "$sdk/sysroot"; }
mkdir -p "$out"
cd "$mod"
GOOS=openharmony GOARCH=arm64 CGO_ENABLED=1 CC="$(cc clang)" CXX="$(cc clang++)" \
  "$go" build -trimpath -buildvcs=false -buildmode=c-shared \
  -ldflags="-s -w '-extldflags=-Wl,--build-id=sha1 -Wl,-soname,libtandemesh_tailnet.so'" \
  -o "$out/libtandemesh_tailnet.so" .
mv "$out/libtandemesh_tailnet.h" "$mod/build/"
# Without a soname the app's library would record this machine's path to it.
"$sdk/llvm/bin/llvm-readelf" -d "$out/libtandemesh_tailnet.so" | grep -q 'SONAME.*libtandemesh_tailnet.so' ||
  { echo "libtandemesh_tailnet.so has no soname" >&2; exit 1; }
# The app loads the library at run time: it must use TLS descriptors, not the
# initial-exec model stock Go emits.
if "$sdk/llvm/bin/llvm-readelf" -r "$out/libtandemesh_tailnet.so" | grep -q R_AARCH64_TLS_TPREL; then
  echo "unexpected TLS model in libtandemesh_tailnet.so" >&2; exit 1
fi
ls -l "$out/libtandemesh_tailnet.so"
