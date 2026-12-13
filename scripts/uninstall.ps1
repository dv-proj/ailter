# Removes AIlter installed by install.ps1 (or the zip archive): the logon tasks (proxy and tray icon), the files and the PATH entry.
#   irm https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/uninstall.ps1 | iex
# Env:
#   AILTER_INSTALL_DIR  directory to clean (default: %LOCALAPPDATA%\ailter)
#   AILTER_NO_PATH      set to 1 to leave the user PATH untouched
# Config (%APPDATA%\ailter), log and audit files are not touched: remove them by hand if you no longer need them.
# A custom AILTER_INSTALL_DIR keeps its other files; the folder is removed only when empty.
# Note: the default log lives in %LOCALAPPDATA%\ailter and is removed together with the folder.
$ErrorActionPreference = 'Stop'

$dir = if ($env:AILTER_INSTALL_DIR) { $env:AILTER_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'ailter' }
$exe = Join-Path $dir 'ailter.exe'
$trayExe = Join-Path $dir 'ailter-tray.exe'

# throw, not exit: with "irm | iex" an exit would close the user's PowerShell window
if (-not (Test-Path $dir)) { throw "uninstall: $dir not found" }

if (Test-Path $exe) { & $exe uninstall 2>&1 | Out-Null }   # stop and remove the Task Scheduler tasks (proxy and tray)
# a tray started by hand is not a task and would lock its exe: stop ours only
try {
  Get-Process -Name 'ailter-tray' -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -eq $trayExe } | Stop-Process -Force -ErrorAction SilentlyContinue
} catch {}
# The Start menu shortcut, only when it points at our tray exe
try {
  $lnk = Join-Path ([Environment]::GetFolderPath('Programs')) 'AIlter.lnk'
  if (Test-Path $lnk) {
    $target = (New-Object -ComObject WScript.Shell).CreateShortcut($lnk).TargetPath
    if ($target -eq $trayExe) { Remove-Item -Force $lnk }
  }
} catch {}
# Only the default folder belongs to AIlter alone. A custom AILTER_INSTALL_DIR may be a shared bin folder:
# remove just our files there and the folder itself only when it is empty.
$default = Join-Path $env:LOCALAPPDATA 'ailter'
if ($dir -eq $default) {
  Remove-Item -Recurse -Force $dir
} else {
  Remove-Item -Force $exe, $trayExe -ErrorAction SilentlyContinue
  Get-ChildItem -Path $dir -Filter 'ailter.log*' -File -ErrorAction SilentlyContinue | Remove-Item -Force
  if (-not (Get-ChildItem -Path $dir -Force)) { Remove-Item -Force $dir }
}
$gone = -not (Test-Path $dir)
Write-Host $(if ($gone) { "Removed $dir" } else { "Removed AIlter from $dir (other files are left)" })

if ($env:AILTER_NO_PATH -ne '1') {
  $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
  if ($userPath) {
    $entries = @($userPath -split ';' | Where-Object { $_ })
    if ($gone -and ($entries -contains $dir)) {
      [Environment]::SetEnvironmentVariable('Path', (($entries | Where-Object { $_ -ne $dir }) -join ';'), 'User')
      Write-Host "Removed $dir from the user PATH"
    }
  }
}
