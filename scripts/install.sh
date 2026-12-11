#!/bin/sh
# Installs ailter from a GitHub release (Linux and macOS, no Go needed).
#   curl -fsSL https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/install.sh | sh
# Env:
#   AILTER_VERSION      X.Y.Z or vX.Y.Z (default: the latest published release)
#   AILTER_INSTALL_DIR  target directory (default: $HOME/.local/bin)
#   AILTER_BASE_URL     release download base (default: https://github.com/dv-proj/ailter/releases)
set -eu

REPO_URL=${AILTER_BASE_URL:-https://github.com/dv-proj/ailter/releases}
DIR=${AILTER_INSTALL_DIR:-$HOME/.local/bin}

die() { echo "install: $*" >&2; exit 1; }

fetch() { # fetch URL DEST
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL -o "$2" "$1"
  elif command -v wget >/dev/null 2>&1; then
    wget -q -O "$2" "$1"
  else
    die "curl or wget is required"
  fi
}

case $(uname -s) in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) die "unsupported OS: $(uname -s) (Windows: use the installer or the zip archive)" ;;
esac
case $(uname -m) in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) die "unsupported architecture: $(uname -m)" ;;
esac

version=${AILTER_VERSION:-}
if [ -z "$version" ]; then
  command -v curl >/dev/null 2>&1 || die "curl is required to find the latest version; set AILTER_VERSION instead"
  final=$(curl -fsSL -o /dev/null -w '%{url_effective}' "$REPO_URL/latest") || die "cannot resolve the latest release"
  version=${final##*/}
  case $version in v[0-9]*) ;; *) die "no published release found; set AILTER_VERSION" ;; esac
fi
version=${version#v}
tag=v$version

name=ailter_${version}_${os}_${arch}.tar.gz
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "Downloading $name ($tag)"
fetch "$REPO_URL/download/$tag/$name" "$tmp/$name" || die "download failed: $REPO_URL/download/$tag/$name"
fetch "$REPO_URL/download/$tag/SHA256SUMS.txt" "$tmp/SHA256SUMS.txt" || die "cannot download SHA256SUMS.txt"

want=$(awk -v n="$name" '$2 == n || $2 == "*" n { print $1 }' "$tmp/SHA256SUMS.txt")
[ -n "$want" ] || die "$name is not listed in SHA256SUMS.txt"
if command -v sha256sum >/dev/null 2>&1; then
  got=$(sha256sum "$tmp/$name" | awk '{ print $1 }')
elif command -v shasum >/dev/null 2>&1; then
  got=$(shasum -a 256 "$tmp/$name" | awk '{ print $1 }')
else
  die "sha256sum or shasum is required to verify the download"
fi
[ "$want" = "$got" ] || die "checksum mismatch for $name"

tar -xzf "$tmp/$name" -C "$tmp" ailter
mkdir -p "$DIR"
install -m 755 "$tmp/ailter" "$DIR/ailter"
echo "Installed $DIR/ailter ($tag)"

case ":$PATH:" in
  *":$DIR:"*) ;;
  *) echo "Note: $DIR is not in PATH; add it, e.g.: export PATH=\"\$PATH:$DIR\"" ;;
esac
