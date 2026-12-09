# Installs tandemesh-agentd and joins this machine to a Tandemesh plane.
# The Hosts page of the plane gives the full command, for example:
#
#   powershell -NoProfile -ExecutionPolicy Bypass -Command "& ([scriptblock]::Create((irm https://github.com/OpenSlash/tandemesh/releases/download/v0.2.0/install-agentd.ps1))) -Plane https://plane.example.com -Token mjt_..."
#
# agentd runs as a logon task, so the machine comes back after a reboot. The
# join token is single use: agentd saves the machine token it gets and
# registers with that from then on.
param(
  [string]$Plane = $env:TANDEMESH_PLANE_URL,
  [string]$Token = $env:TANDEMESH_JOIN_TOKEN,
  # agentd release to install; default: the newest release.
  [string]$Version = '',
  [string]$ReleaseUrl = $(if ($env:TANDEMESH_RELEASE_URL) { $env:TANDEMESH_RELEASE_URL } else { 'https://github.com/OpenSlash/tandemesh/releases/download' }),
  # Refuse remote terminals from the plane.
  [switch]$NoTerminal,
  # Reach the plane through agentd's own Tailscale node.
  [switch]$Tailscale,
  # Join the tailnet without a browser (implies -Tailscale). Use a one-off key.
  [string]$TailscaleAuthKey = $env:TANDEMESH_TAILSCALE_AUTHKEY,
  # Headscale or another control server (implies -Tailscale).
  [string]$TailscaleControlUrl = $env:TANDEMESH_TAILSCALE_CONTROL_URL
)
$ErrorActionPreference = 'Stop'
if (-not $Plane -or -not $Token) {
  throw 'usage: install-agentd.ps1 -Plane URL -Token TOKEN (copy the command from the plane''s Hosts page)'
}
$Plane = $Plane.TrimEnd('/')
$ReleaseUrl = $ReleaseUrl.TrimEnd('/')
$terminal = if ($NoTerminal -or $env:TANDEMESH_TERMINAL -eq 'off') { 'false' } else { 'true' }
$tsArgs = @()
if ($Tailscale -or $TailscaleAuthKey -or $TailscaleControlUrl -or $env:TANDEMESH_TAILSCALE -eq 'on') {
  $tsArgs = @('-tailscale')
  if ($TailscaleAuthKey) { $tsArgs += @('-tailscale-authkey', $TailscaleAuthKey) }
  if ($TailscaleControlUrl) { $tsArgs += @('-tailscale-control-url', $TailscaleControlUrl) }
}
if (-not $Version) {
  # Every release so far is a prerelease, which /releases/latest skips, and
  # the list is not in version order (rc.9 comes before rc.10): sort it here.
  # A release outranks its release candidates.
  $tags = (Invoke-RestMethod 'https://api.github.com/repos/OpenSlash/tandemesh/releases?per_page=30').tag_name
  $Version = $tags | Sort-Object `
    { [version](($_.TrimStart('v') -split '-', 2)[0]) },
    { if ($_ -match '-') { 0 } else { 1 } },
    { if ($_ -match '-.*\.(\d+)$') { [int]$Matches[1] } else { 0 } } |
    Select-Object -Last 1
}
$Version = $Version.TrimStart('v')

$asset = 'tandemesh-agentd-windows-amd64.exe'
$dir = Join-Path $env:LOCALAPPDATA 'Tandemesh'
$dest = Join-Path $dir 'tandemesh-agentd.exe'
$work = Join-Path $dir 'work'
$tmp = Join-Path $env:TEMP $asset
New-Item -ItemType Directory -Force -Path $dir, $work | Out-Null
Write-Host "Downloading tandemesh-agentd $Version for windows/amd64..."
Invoke-WebRequest -UseBasicParsing "$ReleaseUrl/v$Version/$asset" -OutFile $tmp
# Windows PowerShell cannot check the Ed25519 signature on the checksums;
# agentd checks it on every upgrade, and this script is only as trustworthy
# as where it was fetched from.
# GitHub serves it as application/octet-stream, for which Windows PowerShell
# returns bytes as .Content; read it from a file instead.
$sumsFile = "$tmp.sha256"
Invoke-WebRequest -UseBasicParsing "$ReleaseUrl/v$Version/agentd-checksums.txt" -OutFile $sumsFile
$sums = [IO.File]::ReadAllText($sumsFile)
Remove-Item $sumsFile -Force
$want = ($sums -split "`n" | Where-Object { $_ -match "\s\*?$([regex]::Escape($asset))\s*$" } | ForEach-Object { ($_ -split '\s+')[0] }) | Select-Object -First 1
$got = (Get-FileHash -Algorithm SHA256 $tmp).Hash.ToLower()
if (-not $want -or $want.ToLower() -ne $got) {
  Remove-Item $tmp -Force
  throw "checksum mismatch for $asset; not installing"
}
Get-ScheduledTask -TaskName 'Tandemesh agentd' -ErrorAction SilentlyContinue | Stop-ScheduledTask -ErrorAction SilentlyContinue
$running = Get-Process tandemesh-agentd -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $dest }
$running | Stop-Process -Force
# The old agentd keeps its file locked until it has exited.
$running | Wait-Process -Timeout 15 -ErrorAction SilentlyContinue
# A running or not yet released executable cannot be replaced, but it can be
# renamed out of the way; the next install removes the leftover.
$old = "$dest.old"
Remove-Item $old -Force -ErrorAction SilentlyContinue
if (Test-Path $dest) { Rename-Item $dest (Split-Path $old -Leaf) -Force }
Move-Item -Force $tmp $dest

# With a log file agentd closes the console window the logon task opens;
# `tandemesh-agentd logs` follows the file.
$log = Join-Path $dir 'agentd.log'
$argv = (@('-plane', $Plane, '-token', $Token, '-labels', 'os=windows,arch=amd64', '-runner', 'acp', '-workdir', $work, "-terminal=$terminal", '-log-file', $log) + $tsArgs) |
  ForEach-Object { '"' + ($_ -replace '"', '\"') + '"' }
try {
  $action = New-ScheduledTaskAction -Execute $dest -Argument ($argv -join ' ') -WorkingDirectory $dir
  $trigger = New-ScheduledTaskTrigger -AtLogOn -User $env:USERNAME
  $settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1)
  Register-ScheduledTask -TaskName 'Tandemesh agentd' -Action $action -Trigger $trigger -Settings $settings -Force | Out-Null
  $since = [DateTimeOffset]::UtcNow.ToUnixTimeSeconds()
  Start-ScheduledTask -TaskName 'Tandemesh agentd'
  Write-Host "tandemesh-agentd runs at logon (scheduled task 'Tandemesh agentd'). Logs: $log"
} catch {
  Write-Host "Could not register a logon task ($_); starting in the foreground..."
  & $dest -plane $Plane -token $Token -labels 'os=windows,arch=amd64' -runner acp -workdir $work "-terminal=$terminal" @tsArgs
}
# Wait here until the task has joined, so the Tailscale sign-in link and any
# error show in this window; Ctrl-C leaves agentd running.
if ($since -and [Environment]::UserInteractive) {
  $waitFor = if ($tsArgs.Count -gt 0 -and -not $TailscaleAuthKey) { '15m' } else { '2m' }
  & $dest wait -since $since -timeout $waitFor
}
