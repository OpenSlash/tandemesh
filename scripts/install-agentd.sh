#!/bin/sh
# Installs tandemesh-agentd and joins this machine to a Tandemesh plane.
# The Hosts page of the plane gives the full command, for example:
#
#   curl -fsSL https://github.com/OpenSlash/tandemesh/releases/download/v0.2.0/install-agentd.sh |
#     sh -s -- --plane https://plane.example.com --token mjt_...
#
# Options (or the environment variable in brackets):
#   --plane URL        plane to join (TANDEMESH_PLANE_URL)
#   --token TOKEN      join token from the Hosts page (TANDEMESH_JOIN_TOKEN)
#   --version X.Y.Z    agentd release to install; default: the newest release
#   --release-url URL  where releases are downloaded (TANDEMESH_RELEASE_URL)
#   --no-terminal      refuse remote terminals from the plane (TANDEMESH_TERMINAL=off)
#   --tailscale        reach the plane through agentd's own Tailscale node (TANDEMESH_TAILSCALE=on)
#   --tailscale-authkey KEY   join the tailnet without a browser; implies --tailscale
#                      (TANDEMESH_TAILSCALE_AUTHKEY). Use a one-off key.
#   --tailscale-control-url URL   Headscale or another control server
#                      (TANDEMESH_TAILSCALE_CONTROL_URL)
#
# agentd runs as a per-user service, so the machine comes back after a
# reboot. The join token is single use: agentd saves the machine token it
# gets and registers with that from then on.
set -eu

PLANE=${TANDEMESH_PLANE_URL:-}
TOKEN=${TANDEMESH_JOIN_TOKEN:-}
VERSION=""
RELEASES=${TANDEMESH_RELEASE_URL:-https://github.com/OpenSlash/tandemesh/releases/download}
TERMINAL=true
[ "${TANDEMESH_TERMINAL:-}" = off ] && TERMINAL=false
TS=${TANDEMESH_TAILSCALE:-}
TS_AUTHKEY=${TANDEMESH_TAILSCALE_AUTHKEY:-}
TS_CONTROL=${TANDEMESH_TAILSCALE_CONTROL_URL:-}
while [ $# -gt 0 ]; do
  case "$1" in
    --plane) PLANE=$2; shift 2 ;;
    --token) TOKEN=$2; shift 2 ;;
    --version) VERSION=${2#v}; shift 2 ;;
    --release-url) RELEASES=$2; shift 2 ;;
    --no-terminal) TERMINAL=false; shift ;;
    --tailscale) TS=on; shift ;;
    --tailscale-authkey) TS=on; TS_AUTHKEY=$2; shift 2 ;;
    --tailscale-control-url) TS=on; TS_CONTROL=$2; shift 2 ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
done
if [ -z "$PLANE" ] || [ -z "$TOKEN" ]; then
  echo "usage: install-agentd.sh --plane URL --token TOKEN (copy the command from the plane's Hosts page)" >&2
  exit 2
fi
PLANE=${PLANE%/}
RELEASES=${RELEASES%/}

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)
case "$OS" in
  linux|darwin) ;;
  *) echo "unsupported operating system: $OS" >&2; exit 1 ;;
esac
case "$ARCH" in
  x86_64|amd64) ARCH=amd64 ;;
  arm64|aarch64) ARCH=arm64 ;;
  *) echo "unsupported architecture: $ARCH" >&2; exit 1 ;;
esac

# newest_version picks the highest of X.Y.Z or X.Y.Z-rc.N lines; a release
# outranks its release candidates.
newest_version() {
  awk '{ n = split($0, p, /[.-]/); pre = index($0, "-") > 0
         printf "%06d%06d%06d%d%06d %s\n", p[1], p[2], p[3], pre ? 0 : 1, pre ? p[n] : 0, $0 }' |
    sort | tail -n 1 | cut -d' ' -f2
}

if [ -z "$VERSION" ]; then
  # Every release so far is a prerelease, which /releases/latest skips, and
  # the list is not in version order (rc.9 comes before rc.10): sort it here.
  VERSION=$(curl -fsSL "https://api.github.com/repos/OpenSlash/tandemesh/releases?per_page=30" |
    sed -n 's/.*"tag_name": *"v\{0,1\}\([^"]*\)".*/\1/p' | newest_version)
  [ -n "$VERSION" ] || { echo "cannot find the newest release; pass --version" >&2; exit 1; }
fi

ASSET="tandemesh-agentd-$OS-$ARCH"
DEST="$HOME/.local/bin/tandemesh-agentd"
WORK="$HOME/.tandemesh/work"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
mkdir -p "$(dirname "$DEST")" "$WORK"
echo "Downloading tandemesh-agentd $VERSION for $OS/$ARCH..."
curl -fsSL "$RELEASES/v$VERSION/$ASSET" -o "$TMP/$ASSET"
curl -fsSL "$RELEASES/v$VERSION/agentd-checksums.txt" -o "$TMP/checksums.txt"
# The checksums carry the release key's signature, so a mirror cannot swap
# the binary. Checking it needs an openssl with Ed25519 (most Linux; not
# the LibreSSL in macOS); agentd itself checks it on every upgrade.
RELEASE_KEY=MCowBQYDK2VwAyEAVVIEPM9Lw1JOnvNcOkeRRUNMWefUDBQKaCrkg3UVzYU=
printf -- '-----BEGIN PUBLIC KEY-----\n%s\n-----END PUBLIC KEY-----\n' "$RELEASE_KEY" > "$TMP/release.pem"
if ! curl -fsSL "$RELEASES/v$VERSION/agentd-checksums.txt.sig" -o "$TMP/checksums.sig" 2>/dev/null; then
  echo "note: release $VERSION has no checksum signature; relying on the checksum" >&2
elif command -v openssl >/dev/null 2>&1 && openssl pkey -pubin -in "$TMP/release.pem" -noout >/dev/null 2>&1; then
  printf 'tandemesh-agentd-checksums-v1\n%s\n' "$VERSION" > "$TMP/signed"
  cat "$TMP/checksums.txt" >> "$TMP/signed"
  tr -d '\r\n' < "$TMP/checksums.sig" | openssl base64 -d -A -out "$TMP/checksums.bin"
  if ! openssl pkeyutl -verify -pubin -inkey "$TMP/release.pem" -rawin -in "$TMP/signed" -sigfile "$TMP/checksums.bin" >/dev/null 2>&1; then
    echo "the checksums of release $VERSION are not signed by the release key; not installing" >&2
    exit 1
  fi
  echo "Release signature verified."
else
  echo "note: this openssl cannot check Ed25519 signatures; relying on the checksum" >&2
fi
WANT=$(awk -v f="$ASSET" '$2 == f || $2 == "*" f { print $1 }' "$TMP/checksums.txt")
if command -v sha256sum >/dev/null 2>&1; then
  GOT=$(sha256sum "$TMP/$ASSET" | awk '{ print $1 }')
else
  GOT=$(shasum -a 256 "$TMP/$ASSET" | awk '{ print $1 }')
fi
if [ -z "$WANT" ] || [ "$WANT" != "$GOT" ]; then
  echo "checksum mismatch for $ASSET; not installing" >&2
  exit 1
fi
chmod +x "$TMP/$ASSET"
mv "$TMP/$ASSET" "$DEST"
LABELS="os=$OS,arch=$ARCH"

run_foreground() {
  echo "Starting tandemesh-agentd in the foreground (it stops with this shell)..."
  if [ "$TS" = on ]; then
    export TANDEMESH_TAILSCALE=on TANDEMESH_TAILSCALE_AUTHKEY="$TS_AUTHKEY" TANDEMESH_TAILSCALE_CONTROL_URL="$TS_CONTROL"
  fi
  exec "$DEST" -plane "$PLANE" -token "$TOKEN" -labels "$LABELS" -runner acp -workdir "$WORK" -terminal="$TERMINAL"
}

# follow waits in the terminal until the service has joined, so the sign-in
# link and any error show here rather than only in the log. Ctrl-C or a
# non-interactive run leave agentd running in the background.
follow() {
  [ -t 1 ] || return 0
  if [ "$TS" = on ] && [ -z "$TS_AUTHKEY" ]; then wait_for=15m; else wait_for=2m; fi
  "$DEST" wait -since "$SINCE" -timeout "$wait_for" || true
}

xml() { printf '%s' "$1" | sed -e 's/&/\&amp;/g' -e 's/</\&lt;/g' -e 's/>/\&gt;/g'; }

if [ "$OS" = darwin ]; then
  LABEL=dev.tandemesh.agentd
  PLIST="$HOME/Library/LaunchAgents/$LABEL.plist"
  LOG="$HOME/Library/Logs/tandemesh-agentd.log"
  mkdir -p "$(dirname "$PLIST")" "$(dirname "$LOG")"
  cat > "$PLIST" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>$LABEL</string>
  <key>ProgramArguments</key><array>
    <string>$(xml "$DEST")</string>
    <string>-plane</string><string>$(xml "$PLANE")</string>
    <string>-token</string><string>$(xml "$TOKEN")</string>
    <string>-labels</string><string>$LABELS</string>
    <string>-runner</string><string>acp</string>
    <string>-workdir</string><string>$(xml "$WORK")</string>
    <string>-terminal=$TERMINAL</string>
  </array>
  <key>EnvironmentVariables</key><dict>
    <key>PATH</key><string>$(xml "$PATH")</string>
$(if [ "$TS" = on ]; then printf '    <key>TANDEMESH_TAILSCALE</key><string>on</string>\n    <key>TANDEMESH_TAILSCALE_AUTHKEY</key><string>%s</string>\n    <key>TANDEMESH_TAILSCALE_CONTROL_URL</key><string>%s</string>\n' "$(xml "$TS_AUTHKEY")" "$(xml "$TS_CONTROL")"; fi)
  </dict>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardOutPath</key><string>$(xml "$LOG")</string>
  <key>StandardErrorPath</key><string>$(xml "$LOG")</string>
</dict></plist>
PLIST
  chmod 600 "$PLIST"
  DOMAIN="gui/$(id -u)"
  SINCE=$(date +%s)
  launchctl bootout "$DOMAIN/$LABEL" 2>/dev/null || true
  if launchctl bootstrap "$DOMAIN" "$PLIST" 2>/dev/null || launchctl load -w "$PLIST" 2>/dev/null; then
    echo "tandemesh-agentd runs as a login service ($LABEL). Logs: $LOG"
    follow
    exit 0
  fi
  run_foreground
fi

if command -v systemctl >/dev/null 2>&1 && systemctl --user show-environment >/dev/null 2>&1; then
  UNIT="$HOME/.config/systemd/user/tandemesh-agentd.service"
  mkdir -p "$(dirname "$UNIT")"
  # systemd unquotes and expands %specifiers everywhere, $VARS only in ExecStart.
  qenv() { printf '"%s"' "$(printf '%s' "$1" | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g' -e 's/%/%%/g')"; }
  q() { qenv "$(printf '%s' "$1" | sed -e 's/\$/$$/g')"; }
  cat > "$UNIT" <<UNIT
[Unit]
Description=Tandemesh agentd
After=network-online.target
Wants=network-online.target

[Service]
Environment=$(qenv "PATH=$PATH")
$(if [ "$TS" = on ]; then printf 'Environment=TANDEMESH_TAILSCALE=on\nEnvironment=%s\nEnvironment=%s\n' "$(qenv "TANDEMESH_TAILSCALE_AUTHKEY=$TS_AUTHKEY")" "$(qenv "TANDEMESH_TAILSCALE_CONTROL_URL=$TS_CONTROL")"; fi)
ExecStart=$(q "$DEST") -plane $(q "$PLANE") -token $(q "$TOKEN") -labels $(q "$LABELS") -runner acp -workdir $(q "$WORK") -terminal=$TERMINAL
Restart=always
RestartSec=5

[Install]
WantedBy=default.target
UNIT
  chmod 600 "$UNIT"
  systemctl --user daemon-reload
  systemctl --user enable tandemesh-agentd.service >/dev/null
  SINCE=$(date +%s)
  systemctl --user restart tandemesh-agentd.service
  # Without lingering the service stops at logout and waits for a login after boot.
  loginctl enable-linger "$(id -un)" 2>/dev/null || echo "Note: run 'sudo loginctl enable-linger $(id -un)' to keep agentd running without a login."
  echo "tandemesh-agentd runs as a user service. Logs: journalctl --user -u tandemesh-agentd -f"
  follow
  exit 0
fi

run_foreground
