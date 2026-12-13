#!/usr/bin/env bash
# Builds and packs AIlter exactly as the release does. One script for both
# "task build:*" (Taskfile.yml) and .github/workflows/release.yml, so the target
# list, the flags and the archive names live in one place.
#
#   scripts/build.sh targets [GOOS]                         one "os/arch" per line
#   scripts/build.sh matrix [GOOS]                          the same as a GitHub Actions matrix (JSON)
#   scripts/build.sh build VERSION GOOS GOARCH [BIN]        binaries into build/<os>_<arch>/ (BIN: ailter or ailter-tray)
#   scripts/build.sh pack VERSION GOOS GOARCH               archive from build/<os>_<arch>/ into build/dist/
#   scripts/build.sh all VERSION [GOOS [GOARCH]]            build + pack for every target, for one OS, or for one target
#
# Environment: NO_PACK=1 makes "all" build only (no archives, no zip needed).
# ailter-tray (tray icon) is built without cgo on Windows and Linux only; macOS
# would need cgo (a native toolchain), so the darwin archives have no tray.
set -euo pipefail

TARGETS=(linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64)

cd "$(dirname "$0")/.."

die() { echo "build.sh: $*" >&2; exit 1; }

# targets [GOOS]: the entries of TARGETS, filtered by OS when given.
list_targets() {
  local t
  for t in "${TARGETS[@]}"; do
    if [ -z "${1:-}" ] || [ "${t%%/*}" = "$1" ]; then echo "$t"; fi
  done
}

cmd_targets() { list_targets "${1:-}"; }

cmd_matrix() {
  local out="" t
  while read -r t; do
    out="${out}${out:+,}{\"goos\":\"${t%%/*}\",\"goarch\":\"${t##*/}\"}"
  done < <(list_targets "${1:-}")
  [ -n "$out" ] || die "no targets for OS '${1:-}'"
  echo "{\"include\":[$out]}"
}

check_target() {
  local t="$1/$2"
  list_targets | grep -qx "$t" || die "unsupported target $t (supported: ${TARGETS[*]})"
}

# has_tray GOOS: whether ailter-tray exists for the OS.
has_tray() { [ "$1" = windows ] || [ "$1" = linux ]; }

out_dir() { echo "build/$1_$2"; }

cmd_build() {
  local version="${1:?VERSION}" goos="${2:?GOOS}" goarch="${3:?GOARCH}" only="${4:-}"
  check_target "$goos" "$goarch"
  case "$only" in ""|ailter|ailter-tray) ;; *) die "BIN must be ailter or ailter-tray, got '$only'" ;; esac
  if [ "$only" = ailter-tray ] && ! has_tray "$goos"; then die "ailter-tray is not built for $goos"; fi
  local dir ext="" ld="-s -w -X main.version=${version}"
  dir=$(out_dir "$goos" "$goarch")
  [ "$goos" = windows ] && ext=".exe"
  mkdir -p "$dir"
  export GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=0
  if [ -z "$only" ] || [ "$only" = ailter ]; then
    go build -trimpath -ldflags "$ld" -o "$dir/ailter${ext}" ./cmd/ailter
    echo "built $dir/ailter${ext}"
  fi
  if { [ -z "$only" ] || [ "$only" = ailter-tray ]; } && has_tray "$goos"; then
    local tld="$ld"
    [ "$goos" = windows ] && tld="$ld -H windowsgui"
    go build -trimpath -ldflags "$tld" -o "$dir/ailter-tray${ext}" ./cmd/ailter-tray
    echo "built $dir/ailter-tray${ext}"
  fi
}

cmd_pack() {
  local version="${1:?VERSION}" goos="${2:?GOOS}" goarch="${3:?GOARCH}"
  check_target "$goos" "$goarch"
  local dir ext="" name abs files
  dir=$(out_dir "$goos" "$goarch")
  [ "$goos" = windows ] && ext=".exe"
  files=("ailter${ext}")
  has_tray "$goos" && files+=("ailter-tray${ext}")
  local f
  for f in "${files[@]}"; do [ -f "$dir/$f" ] || die "$dir/$f is missing (run build first)"; done
  mkdir -p build/dist
  abs="$(pwd)/build/dist"
  name="ailter_${version}_${goos}_${goarch}"
  if [ "$goos" = windows ]; then
    rm -f "$abs/${name}.zip"
    if command -v zip >/dev/null 2>&1; then
      (cd "$dir" && zip -q "$abs/${name}.zip" "${files[@]}")
    elif command -v python3 >/dev/null 2>&1; then
      (cd "$dir" && python3 -m zipfile -c "$abs/${name}.zip" "${files[@]}")
    else
      die "zip or python3 is needed to make ${name}.zip (or set NO_PACK=1)"
    fi
    echo "packed build/dist/${name}.zip"
  else
    tar -czf "$abs/${name}.tar.gz" -C "$dir" "${files[@]}"
    echo "packed build/dist/${name}.tar.gz"
  fi
}

cmd_all() {
  local version="${1:?VERSION}" goos="${2:-}" goarch="${3:-}" t os arch n=0
  if [ -n "$goos" ] && [ -n "$goarch" ]; then check_target "$goos" "$goarch"; fi
  while read -r t; do
    os="${t%%/*}"; arch="${t##*/}"
    if [ -n "$goarch" ] && [ "$arch" != "$goarch" ]; then continue; fi
    cmd_build "$version" "$os" "$arch"
    if [ -z "${NO_PACK:-}" ]; then cmd_pack "$version" "$os" "$arch"; fi
    n=$((n + 1))
  done < <(list_targets "$goos")
  [ "$n" -gt 0 ] || die "no targets for '${goos}/${goarch}'"
}

sub="${1:-}"
[ -n "$sub" ] || die "usage: build.sh targets|matrix|build|pack|all ... (see the header of the script)"
shift
case "$sub" in
  targets) cmd_targets "$@" ;;
  matrix)  cmd_matrix "$@" ;;
  build)   cmd_build "$@" ;;
  pack)    cmd_pack "$@" ;;
  all)     cmd_all "$@" ;;
  *)       die "unknown command '$sub'" ;;
esac
