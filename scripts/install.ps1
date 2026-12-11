# Installs ailter from a GitHub release (Windows, no Go needed, no administrator rights).
#   irm https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/install.ps1 | iex
# Env:
#   AILTER_VERSION      X.Y.Z or vX.Y.Z (default: the latest published release)
#   AILTER_INSTALL_DIR  target directory (default: %LOCALAPPDATA%\ailter)
#   AILTER_AUTOSTART    set to 1 to also run "ailter install -now" (start at logon)
#   AILTER_NO_PATH      set to 1 to leave the user PATH untouched
#   AILTER_BASE_URL     release download base (default: https://github.com/dv-proj/ailter/releases)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
try { [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12 } catch {}

# throw, not exit: with "irm | iex" an exit would close the user's PowerShell window
function Fail($msg) { throw "install: $msg" }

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
  if (Test-Path $exe) { & $exe uninstall 2>&1 | Out-Null }   # stop the logon task so the exe is not locked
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

if ($env:AILTER_AUTOSTART -eq '1') { & $exe install -now }
