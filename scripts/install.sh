#!/bin/sh
# Installs ailter from a GitHub release (Linux and macOS, no Go needed).
#   curl -fsSL https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/install.sh | sh
# Env:
#   AILTER_VERSION      X.Y.Z or vX.Y.Z (default: the latest published release)
#   AILTER_INSTALL_DIR  target directory (default: $HOME/.local/bin)
#   AILTER_BASE_URL     release download base (default: https://github.com/dv-proj/ailter/releases)
#   AILTER_AUTOSTART    1 = also set up a per-user background service (systemd user unit on Linux,
#                       launchd agent on macOS); 0 = do not ask and do not set it up;
#                       unset = ask (answer read from the terminal, default No)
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
DIR=$(cd "$DIR" && pwd)
install -m 755 "$tmp/ailter" "$DIR/ailter"
echo "Installed $DIR/ailter ($tag)"

case ":$PATH:" in
  *":$DIR:"*) ;;
  *) echo "Note: $DIR is not in PATH; add it, e.g.: export PATH=\"\$PATH:$DIR\"" ;;
esac

LABEL=io.github.dv-proj.ailter
CFG_DIR=${XDG_CONFIG_HOME:-$HOME/.config}
CONFIG=$CFG_DIR/ailter/config.json
UNIT=$CFG_DIR/systemd/user/ailter.service
PLIST=$HOME/Library/LaunchAgents/$LABEL.plist
if [ "$os" = darwin ]; then
  LOGFILE=$HOME/Library/Logs/ailter.log
else
  LOGFILE=$HOME/.local/state/ailter/ailter.log
fi

warn() { echo "Warning: $*" >&2; }

# Quotes a value for a systemd unit file: backslash and quote escaped, % and $ doubled.
unit_quote() {
  printf '"%s"' "$(printf '%s' "$1" | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g' -e 's/%/%%/g' -e 's/\$/$$/g')"
}

xml_escape() {
  printf '%s' "$1" | sed -e 's/&/\&amp;/g' -e 's/</\&lt;/g' -e 's/>/\&gt;/g' -e 's/"/\&quot;/g' -e "s/'/\&apos;/g"
}

# Creates the config only if it is missing; an existing one is never touched.
ensure_config() {
  [ -e "$CONFIG" ] && return 0
  mkdir -p "$(dirname "$CONFIG")" "$(dirname "$LOGFILE")" || return 1
  ( umask 077
    printf '{"default":{"log":{"path":"%s"}}}\n' "$LOGFILE" >"$CONFIG" ) || return 1
  chmod 600 "$CONFIG" 2>/dev/null || :
  echo "Created $CONFIG"
}

setup_systemd() {
  if ! command -v systemctl >/dev/null 2>&1 || ! systemctl --user show-environment >/dev/null 2>&1; then
    warn "systemd user session is not available; skipping the background service (see docs/MANUAL.md, Run in the background)"
    return 0
  fi
  ensure_config || return 1
  mkdir -p "$(dirname "$UNIT")" || return 1
  {
    echo "[Unit]"
    echo "Description=ailter filtering proxy"
    echo "After=network-online.target"
    echo
    echo "[Service]"
    echo "ExecStart=$(unit_quote "$DIR/ailter") serve -config $(unit_quote "$CONFIG")"
    echo "Restart=on-failure"
    echo "RestartSec=3"
    echo
    echo "[Install]"
    echo "WantedBy=default.target"
  } >"$UNIT" || return 1
  systemctl --user daemon-reload || return 1
  systemctl --user enable --now ailter || return 1
  echo "Background service enabled: systemctl --user status ailter"
  echo "Note: to start it at boot without a login, run once: loginctl enable-linger \"\$USER\""
}

setup_launchd() {
  ensure_config || return 1
  mkdir -p "$(dirname "$PLIST")" "$(dirname "$LOGFILE")" || return 1
  bin=$(xml_escape "$DIR/ailter")
  cfg=$(xml_escape "$CONFIG")
  log=$(xml_escape "$LOGFILE")
  cat >"$PLIST" <<PLISTEND || return 1
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>$LABEL</string>
  <key>ProgramArguments</key>
  <array>
    <string>$bin</string>
    <string>serve</string>
    <string>-config</string>
    <string>$cfg</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>$log</string>
  <key>StandardErrorPath</key>
  <string>$log</string>
</dict>
</plist>
PLISTEND
  uid=$(id -u)
  launchctl bootout "gui/$uid/$LABEL" >/dev/null 2>&1 || :
  launchctl bootstrap "gui/$uid" "$PLIST" || return 1
  echo "Background service loaded: launchctl print gui/$uid/$LABEL"
}

# Upgrade: an existing service is restarted without asking.
restart_service() {
  if [ "$os" = darwin ]; then
    [ -e "$PLIST" ] || return 1
    command -v launchctl >/dev/null 2>&1 || return 0
    launchctl kickstart -k "gui/$(id -u)/$LABEL" || { warn "cannot restart the launchd agent"; return 0; }
  else
    [ -e "$UNIT" ] || return 1
    command -v systemctl >/dev/null 2>&1 || return 0
    systemctl --user restart ailter || { warn "cannot restart the ailter service"; return 0; }
  fi
  echo "Restarted the background service"
}

want_autostart() {
  case ${AILTER_AUTOSTART:-} in
    1) return 0 ;;
    0) return 1 ;;
  esac
  if ( : </dev/tty ) 2>/dev/null; then
    printf 'Run ailter in the background at login (systemd user service / launchd agent)? [y/N] ' >/dev/tty
    ans=
    read -r ans </dev/tty || ans=
    case $ans in y | Y | yes | YES | Yes) return 0 ;; esac
    return 1
  fi
  echo "Note: to run ailter in the background at login, rerun with AILTER_AUTOSTART=1 (see docs/MANUAL.md, Run in the background)"
  return 1
}

if restart_service; then
  :
elif want_autostart; then
  if [ "$os" = darwin ]; then
    setup_launchd || warn "background service setup failed (the binary is installed); see docs/MANUAL.md, Run in the background"
  else
    setup_systemd || warn "background service setup failed (the binary is installed); see docs/MANUAL.md, Run in the background"
  fi
fi
