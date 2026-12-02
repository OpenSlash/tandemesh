package api

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

func (s *Server) downloadAgentd(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/download/agentd/"), "/")
	if len(parts) != 2 {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "unknown agentd platform")
		return
	}
	osName, arch := parts[0], parts[1]
	switch osName {
	case "windows", "darwin", "linux":
	default:
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "unsupported operating system")
		return
	}
	switch arch {
	case "amd64", "arm64":
	default:
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "unsupported architecture")
		return
	}
	name := fmt.Sprintf("tandemesh-agentd-%s-%s", osName, arch)
	if osName == "windows" {
		name += ".exe"
	}
	path := filepath.Join(s.cfg.AgentdDir, name)
	if _, err := os.Stat(path); err == nil {
		http.ServeFile(w, r, path)
		return
	}
	// A plane shipped with agentd (the desktop app) serves its own copy to
	// machines like itself: same version, no internet needed.
	if osName == runtime.GOOS && arch == runtime.GOARCH {
		if bundled := bundledAgentd(); bundled != "" {
			http.ServeFile(w, r, bundled)
			return
		}
	}
	// Without a local copy, send the machine to the release matching this
	// plane, so agentd and plane speak the same protocol.
	if url := agentdReleaseURL(s.cfg.AgentdReleaseURL, Version, name); url != "" {
		http.Redirect(w, r, url, http.StatusFound)
		return
	}
	writeErr(w, http.StatusNotFound, "E_AGENTD", "agentd binary is not published for "+osName+"/"+arch+
		"; development builds serve it from TANDEMESH_AGENTD_DIR")
}

// planeExecutable is replaced in tests.
var planeExecutable = os.Executable

// bundledAgentd is the agentd next to the plane binary, if there is one.
func bundledAgentd() string {
	exe, err := planeExecutable()
	if err != nil {
		return ""
	}
	name := "tandemesh-agentd"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(filepath.Dir(exe), name)
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return path
	}
	return ""
}

// devVersion matches builds between releases: 0.1.0-dev, 0.1.0-12-gabc1234.
var devVersion = regexp.MustCompile(`(^|-)dev$|-\d+-g[0-9a-f]+$`)

// agentdReleaseURL is where the release of version publishes an agentd
// asset, or "" when version has no release.
func agentdReleaseURL(base, version, asset string) string {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if base == "" || version == "" || version == "0.0.0" || devVersion.MatchString(version) {
		return ""
	}
	return strings.TrimRight(base, "/") + "/v" + version + "/" + asset
}

func (s *Server) installAgentdShell(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		writeErr(w, http.StatusBadRequest, "E_TOKEN", "token is required")
		return
	}
	base := publicBase(s, r)
	script := strings.NewReplacer("@BASE@", shellQuote(base), "@TOKEN@", shellQuote(token)).Replace(agentdShellScript)
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	_, _ = w.Write([]byte(script))
}

func (s *Server) installAgentdPowerShell(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		writeErr(w, http.StatusBadRequest, "E_TOKEN", "token is required")
		return
	}
	base := publicBase(s, r)
	script := strings.NewReplacer("@BASE@", powerShellQuote(base), "@TOKEN@", powerShellQuote(token)).Replace(agentdPowerShellScript)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(script))
}

func publicBase(s *Server, r *http.Request) string {
	base := s.cfg.ExternalURL()
	if base == "" || strings.Contains(base, "localhost") || strings.Contains(base, "127.0.0.1") {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		base = scheme + "://" + r.Host
	}
	return base
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func powerShellQuote(value string) string {
	return strings.ReplaceAll(value, "'", "''")
}

// agentdShellScript installs agentd as a per-user service, so the machine
// comes back after a reboot. The join token in it is single use: agentd
// saves the machine token it gets and registers with that from then on.
// The service keeps the installing shell's PATH, where agent CLIs and git
// live; launchd and systemd start with a bare one.
const agentdShellScript = `#!/bin/sh
set -eu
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
PLANE=@BASE@
TOKEN=@TOKEN@
DEST="$HOME/.local/bin/tandemesh-agentd"
WORK="$HOME/.tandemesh/work"
mkdir -p "$(dirname "$DEST")" "$WORK"
echo "Downloading tandemesh-agentd for $OS/$ARCH..."
curl -fsSL "$PLANE/download/agentd/$OS/$ARCH" -o "$DEST.tmp"
chmod +x "$DEST.tmp"
mv "$DEST.tmp" "$DEST"
LABELS="os=$OS,arch=$ARCH"
# The machine's owner decides about remote shells: TANDEMESH_TERMINAL=off.
TERMINAL=true
[ "${TANDEMESH_TERMINAL:-}" = off ] && TERMINAL=false

run_foreground() {
  echo "Starting tandemesh-agentd in the foreground (it stops with this shell)..."
  exec "$DEST" -plane "$PLANE" -token "$TOKEN" -labels "$LABELS" -runner acp -workdir "$WORK" -terminal="$TERMINAL"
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
  <key>EnvironmentVariables</key><dict><key>PATH</key><string>$(xml "$PATH")</string></dict>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardOutPath</key><string>$(xml "$LOG")</string>
  <key>StandardErrorPath</key><string>$(xml "$LOG")</string>
</dict></plist>
PLIST
  chmod 600 "$PLIST"
  DOMAIN="gui/$(id -u)"
  launchctl bootout "$DOMAIN/$LABEL" 2>/dev/null || true
  if launchctl bootstrap "$DOMAIN" "$PLIST" 2>/dev/null || launchctl load -w "$PLIST" 2>/dev/null; then
    echo "tandemesh-agentd runs as a login service ($LABEL). Logs: $LOG"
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
ExecStart=$(q "$DEST") -plane $(q "$PLANE") -token $(q "$TOKEN") -labels $(q "$LABELS") -runner acp -workdir $(q "$WORK") -terminal=$TERMINAL
Restart=always
RestartSec=5

[Install]
WantedBy=default.target
UNIT
  chmod 600 "$UNIT"
  systemctl --user daemon-reload
  systemctl --user enable tandemesh-agentd.service >/dev/null
  systemctl --user restart tandemesh-agentd.service
  # Without lingering the service stops at logout and waits for a login after boot.
  loginctl enable-linger "$(id -un)" 2>/dev/null || echo "Note: run 'sudo loginctl enable-linger $(id -un)' to keep agentd running without a login."
  echo "tandemesh-agentd runs as a user service. Logs: journalctl --user -u tandemesh-agentd -f"
  exit 0
fi

run_foreground
`

// agentdPowerShellScript registers agentd as a logon task for the same reason.
const agentdPowerShellScript = `$ErrorActionPreference = 'Stop'
$plane = '@BASE@'
$token = '@TOKEN@'
$dir = Join-Path $env:LOCALAPPDATA 'Tandemesh'
$dest = Join-Path $dir 'tandemesh-agentd.exe'
$work = Join-Path $dir 'work'
# The machine's owner decides about remote shells: $env:TANDEMESH_TERMINAL = 'off'.
$terminal = if ($env:TANDEMESH_TERMINAL -eq 'off') { 'false' } else { 'true' }
New-Item -ItemType Directory -Force -Path $dir, $work | Out-Null
Write-Host "Downloading tandemesh-agentd for windows/amd64..."
Get-ScheduledTask -TaskName 'Tandemesh agentd' -ErrorAction SilentlyContinue | Stop-ScheduledTask -ErrorAction SilentlyContinue
Get-Process tandemesh-agentd -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $dest } | Stop-Process -Force
Invoke-WebRequest -UseBasicParsing "$plane/download/agentd/windows/amd64" -OutFile $dest
$argv = @('-plane', $plane, '-token', $token, '-labels', 'os=windows,arch=amd64', '-runner', 'acp', '-workdir', $work, "-terminal=$terminal") |
  ForEach-Object { '"' + ($_ -replace '"', '\"') + '"' }
try {
  $action = New-ScheduledTaskAction -Execute $dest -Argument ($argv -join ' ') -WorkingDirectory $dir
  $trigger = New-ScheduledTaskTrigger -AtLogOn -User $env:USERNAME
  $settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1)
  Register-ScheduledTask -TaskName 'Tandemesh agentd' -Action $action -Trigger $trigger -Settings $settings -Force | Out-Null
  Start-ScheduledTask -TaskName 'Tandemesh agentd'
  Write-Host "tandemesh-agentd runs at logon (scheduled task 'Tandemesh agentd')."
} catch {
  Write-Host "Could not register a logon task ($_); starting in the foreground..."
  & $dest -plane $plane -token $token -labels 'os=windows,arch=amd64' -runner acp -workdir $work "-terminal=$terminal"
}
`
