#!/bin/sh
# Builds the embedded Tailscale node for the mobile app from pkg/mobiletailnet:
#   ios      -> apps/mobile/ios/Tailnet/Tailnet.xcframework
#   android  -> apps/mobile/android/app/libs/tailnet.aar (needs ANDROID_HOME with an NDK)
# Needs gomobile: go install golang.org/x/mobile/cmd/gomobile@latest golang.org/x/mobile/cmd/gobind@latest
set -eu
cd "$(dirname "$0")/.."
target=${1:-ios}
case "$target" in
  ios)
    gomobile bind -target ios,iossimulator -iosversion 15.1 \
      -o apps/mobile/ios/Tailnet/Tailnet.xcframework ./pkg/mobiletailnet
    ;;
  android)
    mkdir -p apps/mobile/android/app/libs
    # arm64 for phones, amd64 for the emulator on x86 hosts; release builds set arm64 only.
    gomobile bind -target "${ANDROID_TARGETS:-android/arm64,android/amd64}" -androidapi 24 \
      -o apps/mobile/android/app/libs/tailnet.aar ./pkg/mobiletailnet
    rm -f apps/mobile/android/app/libs/tailnet-sources.jar
    ;;
  *) echo "usage: $0 [ios|android]" >&2; exit 2 ;;
esac
