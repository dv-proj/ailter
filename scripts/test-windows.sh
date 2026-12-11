#!/usr/bin/env bash
# Runs the Go tests as real Windows processes from WSL.
# Syncs the repo into a folder on C:, cross-compiles each package's test binary
# for windows/amd64 and runs it there (cwd = package dir, so testdata and NTFS
# behaviour are the real ones). -race is unavailable (needs cgo) - Linux/CI cover it.
# Usage: scripts/test-windows.sh [extra test flags, e.g. -test.run Name -test.v]
# Env:   WIN_DIR - target folder (default: <Windows %TEMP%>/ailter; if %TEMP% cannot
#        be resolved: /mnt/c/Windows/Temp/ailter)
set -uo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
cd "$ROOT"

if [[ ! -x /mnt/c/Windows/System32/cmd.exe ]]; then
  echo "Windows interop is unavailable (no /mnt/c/Windows/System32/cmd.exe)" >&2
  exit 2
fi

if [[ -z "${WIN_DIR:-}" ]]; then
  win_temp=$(cd /mnt/c && /mnt/c/Windows/System32/cmd.exe /c 'echo %TEMP%' 2>/dev/null | tr -d '\r')
  if [[ -n "$win_temp" && "$win_temp" != '%TEMP%' ]] && win_temp=$(wslpath -u "$win_temp" 2>/dev/null); then
    WIN_DIR="$win_temp/ailter"
  else
    WIN_DIR=/mnt/c/Windows/Temp/ailter
  fi
fi
echo "windows test dir: $WIN_DIR"
mkdir -p "$WIN_DIR"
rsync -a --delete --exclude .git --exclude .idea --exclude /ailter --exclude /bin \
  --exclude '*.test.exe' --exclude coverage.out ./ "$WIN_DIR"/

fail=0
pkgs=0
mapfile -t dirs < <(go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.Dir}}{{end}}' ./...)
for dir in "${dirs[@]}"; do
  rel=${dir#"$ROOT"}
  rel=${rel#/}
  rel=${rel:-.}
  name=$(echo "$rel" | tr '/.' '__')
  exe="$WIN_DIR/$rel/$name.test.exe"
  if ! (cd "$ROOT" && GOOS=windows GOARCH=amd64 go test -c -o "$exe" "./$rel") 2>&1; then
    echo "FAIL build $rel"; fail=1; continue
  fi
  pkgs=$((pkgs + 1))
  out=$(cd "$WIN_DIR/$rel" && "./$name.test.exe" "$@" 2>&1 | tr -d '\r'); rc=${PIPESTATUS[0]}
  if [[ $rc -ne 0 ]]; then
    echo "FAIL $rel (exit $rc)"; printf '%s\n' "$out"; fail=1
  fi
done

if [[ $fail -eq 0 ]]; then echo "windows: ok ($pkgs packages)"; else echo "windows: FAILED"; fi
exit $fail
