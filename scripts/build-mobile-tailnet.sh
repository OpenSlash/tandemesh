#!/bin/sh
# Builds the embedded Tailscale node for the mobile app from pkg/mobiletailnet:
#   ios      -> apps/mobile/ios/Tailnet/Tailnet.xcframework
# Needs gomobile: go install golang.org/x/mobile/cmd/gomobile@latest golang.org/x/mobile/cmd/gobind@latest
set -eu
cd "$(dirname "$0")/.."
target=${1:-ios}
case "$target" in
  ios)
    gomobile bind -target ios,iossimulator -iosversion 15.1 \
      -o apps/mobile/ios/Tailnet/Tailnet.xcframework ./pkg/mobiletailnet
    ;;
  *) echo "usage: $0 [ios]" >&2; exit 2 ;;
esac
