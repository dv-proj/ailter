# Installs AIlter from a GitHub release (Windows, no Go needed, no administrator rights).
#   irm https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/install.ps1 | iex
# Env:
#   AILTER_VERSION      X.Y.Z or vX.Y.Z (default: the latest published release)
#   AILTER_INSTALL_DIR  target directory (default: %LOCALAPPDATA%\ailter)
#   AILTER_AUTOSTART    1: also run "ailter install -now" (start at logon); 0: never ask, skip;
#                       unset: ask in an interactive session (default answer: no)
#   AILTER_TRAY         1: show the AIlter icon in the notification area at logon (ailter install -tray-only -now);
#                       0: never ask, skip; unset: ask in an interactive session (default answer: no).
#                       Only used when the logon task is not set up: "ailter install -now" registers the tray task too
#   AILTER_STATUS       1: switch the status port on (127.0.0.1:8786, or AILTER_STATUS_PORT); 0: never ask, leave it off;
#                       unset: ask when the starter config is written, in an interactive session (default answer: yes,
#                       also without the tray icon). The tray icon, "ailter reload" and "ailter stop" need it
#   AILTER_STATUS_PORT  port (1..65535) of the status port (ailter install -status-port N, ailter init -status-port N):
#                       a new config gets "status_listen": "127.0.0.1:N". Implies AILTER_STATUS=1 and answers the port
#                       question in advance; unset: asked after a yes in an interactive session (default 8786)
#   AILTER_REPLACE_CONFIG  1: if a config already exists, rename it with a date suffix and write the starter config
#                       (one entry per AI provider; ailter install -replace-config); 0: never ask, keep it; unset: ask
#                       in an interactive session when the logon task or the tray icon is set up for the first time
#   AILTER_NO_PATH      set to 1 to leave the user PATH untouched
#   AILTER_START_MENU   0: do not add the "AIlter" tray shortcut to the Start menu (default: add it, no question)
#   AILTER_BASE_URL     release download base (default: https://github.com/dv-proj/ailter/releases)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
try { [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12 } catch {}

# throw, not exit: with "irm | iex" an exit would close the user's PowerShell window
function Fail($msg) { throw "install: $msg" }

function Test-StatusPort($s) {
  $n = 0
  return (($s -match '^[0-9]{1,5}$') -and [int]::TryParse($s, [ref]$n) -and $n -ge 1 -and $n -le 65535)
}

# True when the existing config should be replaced by the starter config (the old one is renamed with a date suffix).
function Get-ReplaceConfig($ask) {
  $cfg = Join-Path $env:APPDATA 'ailter\config.jsonc'
  if (-not (Test-Path $cfg)) { return $false }
  if ($env:AILTER_REPLACE_CONFIG -eq '1') { return $true }
  if ($env:AILTER_REPLACE_CONFIG -eq '0' -or -not $ask) { return $false }
  if (Test-Interactive) {
    try {
      $answer = Read-Host "A config already exists ($cfg). Replace it with the starter config (one entry per AI provider)? The old file is kept with a date suffix. [y/N]"
      return ($answer -match '^\s*(y|yes|д|да)\s*$')
    } catch {}
  }
  return $false
}

function Test-Interactive {
  try { return ([Environment]::UserInteractive -and -not [Console]::IsInputRedirected) } catch { return $false }
}

# The status port: the env value; $null for "off" (AILTER_STATUS=0 or an answer "no"); else (when $ask) the
# interactive answer (default yes, then the port with 3 tries, else 8786), without a console 8786; else $null.
function Get-StatusPort($ask) {
  if ($env:AILTER_STATUS -eq '0') { return $null }
  if ($envPort) { return $envPort }
  if (-not $ask) { return $null }
  $port = 8786
  if ($env:AILTER_STATUS -ne '1' -and (Test-Interactive)) {
    try {
      $answer = Read-Host 'Switch the status port on (127.0.0.1:8786; used by the tray icon, "ailter reload" and "ailter stop")? [Y/n]'
      if ($answer -match '^\s*(n|no|н|нет)\s*$') { return $null }
    } catch {}
    $port = $null
    for ($i = 0; $i -lt 3 -and -not $port; $i++) {
      $answer = ''
      try { $answer = (Read-Host 'Status port [8786]').Trim() } catch {}
      if (-not $answer) { $port = 8786 }
      elseif (Test-StatusPort $answer) { $port = [int]$answer }
      else { Write-Host "Not a port number (1..65535): $answer" }
    }
    if (-not $port) { Write-Warning 'no valid port entered, using 8786'; $port = 8786 }
  }
  try {
    $busy = [Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners() |
      Where-Object { $_.Port -eq $port }
    if ($busy) { Write-Warning "port $port is already in use; pick another one in the config (status_listen)" }
  } catch {}
  return $port
}

# Config arguments for "ailter install" / "ailter init": the replace question first (an upgrade does not ask again),
# then the status port, which is decided when the starter config is written (missing or replaced). It does not
# depend on the tray icon. An existing config is never edited: "ailter" prints the line to add.
function Get-ConfigArgs($askReplace) {
  $cfg = Join-Path $env:APPDATA 'ailter\config.jsonc'
  $replace = Get-ReplaceConfig $askReplace
  $cfgNew = $replace -or -not (Test-Path $cfg)
  $port = Get-StatusPort $cfgNew
  # a kept config: no question, but a first-time setup passes the default port so "ailter" prints the line to add
  if (-not $cfgNew -and -not $port -and $askReplace -and $env:AILTER_STATUS -ne '0') { $port = 8786 }
  $a = @()
  if ($port) { $a += @('-status-port', [string]$port) }
  if ($replace) { $a += '-replace-config' }
  return $a
}

$envPort = $null
if ($env:AILTER_STATUS_PORT) {
  if (-not (Test-StatusPort $env:AILTER_STATUS_PORT)) { Fail "AILTER_STATUS_PORT must be an integer from 1 to 65535, got: $($env:AILTER_STATUS_PORT)" }
  $envPort = [int]$env:AILTER_STATUS_PORT
}

$base = if ($env:AILTER_BASE_URL) { $env:AILTER_BASE_URL } else { 'https://github.com/dv-proj/ailter/releases' }
$dir = if ($env:AILTER_INSTALL_DIR) { $env:AILTER_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'ailter' }

$osArch = ''
try { $osArch = [string][Runtime.InteropServices.RuntimeInformation]::OSArchitecture } catch {}
if (-not $osArch) { $osArch = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE } }
switch -Regex ($osArch) {
  '^(X64|AMD64)$' { $arch = 'amd64' }
  '^ARM64$' { $arch = 'arm64' }
  default { Fail "unsupported architecture: $osArch" }
}

$version = $env:AILTER_VERSION
if (-not $version) {
  try { $version = (Invoke-RestMethod 'https://api.github.com/repos/dv-proj/ailter/releases/latest').tag_name }
  catch { Fail 'cannot find the latest release; set AILTER_VERSION' }
}
$version = $version.TrimStart('v')
$tag = "v$version"
$name = "ailter_${version}_windows_${arch}.zip"

$tmp = Join-Path ([IO.Path]::GetTempPath()) ("ailter-" + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
  Write-Host "Downloading $name ($tag)"
  try {
    Invoke-WebRequest -UseBasicParsing -Uri "$base/download/$tag/$name" -OutFile (Join-Path $tmp $name)
    Invoke-WebRequest -UseBasicParsing -Uri "$base/download/$tag/SHA256SUMS.txt" -OutFile (Join-Path $tmp 'SHA256SUMS.txt')
  } catch { Fail "download failed: $($_.Exception.Message)" }

  $want = $null
  foreach ($line in Get-Content (Join-Path $tmp 'SHA256SUMS.txt')) {
    $parts = $line.Trim() -split '\s+', 2
    if ($parts.Count -eq 2 -and $parts[1].TrimStart('*') -eq $name) { $want = $parts[0]; break }
  }
  if (-not $want) { Fail "$name is not listed in SHA256SUMS.txt" }
  $got = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $name)).Hash
  if ($want -ne $got) { Fail "checksum mismatch for $name" }

  $exe = Join-Path $dir 'ailter.exe'
  # Existing logon tasks are stopped so the exes are not locked, and registered again afterwards.
  $hadTask = $false
  $hadTray = $false
  try { schtasks.exe /Query /TN ailter *> $null; $hadTask = ($LASTEXITCODE -eq 0) } catch {}
  try { schtasks.exe /Query /TN ailter-tray *> $null; $hadTray = ($LASTEXITCODE -eq 0) } catch {}
  if (Test-Path $exe) { & $exe uninstall 2>&1 | Out-Null }
  # a tray that is not (or no longer) a task would lock ailter-tray.exe: stop ours only
  $trayExe = Join-Path $dir 'ailter-tray.exe'
  try {
    Get-Process -Name 'ailter-tray' -ErrorAction SilentlyContinue |
      Where-Object { $_.Path -eq $trayExe } | Stop-Process -Force -ErrorAction SilentlyContinue
  } catch {}
  New-Item -ItemType Directory -Force -Path $dir | Out-Null
  Expand-Archive -Force -Path (Join-Path $tmp $name) -DestinationPath $dir
} finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}

Write-Host "Installed $exe ($tag)"

if ($env:AILTER_NO_PATH -ne '1') {
  $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
  $entries = @(if ($userPath) { $userPath -split ';' | Where-Object { $_ } })
  if ($entries -notcontains $dir) {
    [Environment]::SetEnvironmentVariable('Path', (($entries + $dir) -join ';'), 'User')
    Write-Host "Added $dir to the user PATH (open a new terminal to use it)"
  }
  if ((($env:Path -split ';') -notcontains $dir)) { $env:Path += ";$dir" }
}

$autostart = $false
if ($hadTask -or $env:AILTER_AUTOSTART -eq '1') { $autostart = $true }   # an upgrade keeps an existing task
elseif ($env:AILTER_AUTOSTART -eq '0') { $autostart = $false }
else {
  $interactive = $false
  try { $interactive = [Environment]::UserInteractive -and -not [Console]::IsInputRedirected } catch {}
  if ($interactive) {
    try {
      $answer = Read-Host 'Run AIlter in the background at logon (Task Scheduler task, no administrator rights)? [y/N]'
      $autostart = ($answer -match '^\s*(y|yes|д|да)\s*$')
    } catch {}
  } else {
    Write-Host 'To run AIlter at logon: set AILTER_AUTOSTART=1 and run this script again, or run: ailter install -now'
  }
}
$configDone = $false
if ($autostart) {
  # registers the tray task as well when ailter-tray.exe is next to ailter.exe
  & $exe @(@('install', '-now') + @(Get-ConfigArgs (-not $hadTray)))
  $configDone = $true
} elseif (Test-Path $trayExe) {
  $tray = $false
  if ($hadTray -or $env:AILTER_TRAY -eq '1') { $tray = $true }   # an upgrade keeps an existing tray task
  elseif ($env:AILTER_TRAY -eq '0') { $tray = $false }
  else {
    $interactive = $false
    try { $interactive = [Environment]::UserInteractive -and -not [Console]::IsInputRedirected } catch {}
    if ($interactive) {
      try {
        $answer = Read-Host 'Show the AIlter icon in the notification area (system tray)? [y/N]'
        $tray = ($answer -match '^\s*(y|yes|д|да)\s*$')
      } catch {}
    } else {
      Write-Host 'To show the tray icon at logon: set AILTER_TRAY=1 and run this script again, or run: ailter install -tray-only -now'
    }
  }
  if ($tray) {
    & $exe @(@('install', '-tray-only', '-now') + @(Get-ConfigArgs (-not $hadTray)))
    $configDone = $true
  }
}
if (-not $configDone) {
  # -log only names the file in the commented "log" example of the starter (its directory is audit.path in the "audit" example)
  # A plain install also leaves the starter config (like install.sh); an existing one is kept
  $initArgs = @('init', '-log', (Join-Path $env:LOCALAPPDATA 'ailter\ailter.log')) + @(Get-ConfigArgs $false)
  & $exe @initArgs
}

# Start menu shortcut to the tray (per user, no arguments: the tray finds the config and the status port itself).
# Created again on every run, so an update or a moved install folder fixes it.
if ((Test-Path $trayExe) -and $env:AILTER_START_MENU -ne '0') {
  try {
    $lnk = Join-Path ([Environment]::GetFolderPath('Programs')) 'AIlter.lnk'
    $sc = (New-Object -ComObject WScript.Shell).CreateShortcut($lnk)
    $sc.TargetPath = $trayExe
    $sc.WorkingDirectory = $dir
    $sc.Description = 'AIlter tray icon'
    $sc.Save()
    Write-Host "Start menu shortcut: $lnk"
  } catch { Write-Host "warning: cannot create the Start menu shortcut: $($_.Exception.Message)" }
}
