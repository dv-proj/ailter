#!/bin/sh
# Installs AIlter from a GitHub release (Linux and macOS, no Go needed).
#   curl -fsSL https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/install.sh | sh
# Env:
#   AILTER_VERSION      X.Y.Z or vX.Y.Z (default: the latest published release)
#   AILTER_INSTALL_DIR  target directory (default: $HOME/.local/bin)
#   AILTER_BASE_URL     release download base (default: https://github.com/dv-proj/ailter/releases)
#   AILTER_AUTOSTART    1 = also set up a per-user background service (systemd user unit on Linux,
#                       launchd agent on macOS); 0 = do not ask and do not set it up;
#                       unset = ask (answer read from the terminal, default No)
#   AILTER_TRAY         Linux only, when the release contains ailter-tray: 1 = also show the ailter icon in the
#                       system tray (an autostart entry in ~/.config/autostart, started now when a graphical session
#                       is present); 0 = do not ask and do not set it up; unset = ask in a graphical session
#                       (not on a headless host or WSL), answer read from the terminal, default No
#   AILTER_STATUS       1 = switch the status port on (127.0.0.1:8786, or AILTER_STATUS_PORT); 0 = do not ask and leave it
#                       off; unset = ask when the starter config is written (answer read from the terminal, default Yes,
#                       also on WSL and without the tray icon). The tray icon, "ailter reload" and "ailter stop" need it
#   AILTER_STATUS_PORT  port (1..65535) of the status port, written to the new config as "status_listen": "127.0.0.1:PORT";
#                       implies AILTER_STATUS=1 and answers the port question in advance. Unset: asked after a Yes
#                       when a terminal is present (default 8786). An existing config is never edited
#   AILTER_REPLACE_CONFIG  1 = if a config already exists, rename it with a date suffix and write the starter config
#                       (one entry per AI provider); 0 = never ask, keep it; unset = ask when a terminal is present
#                       and a background service or the tray icon is being set up (default: keep)
set -eu

REPO_URL=${AILTER_BASE_URL:-https://github.com/dv-proj/ailter/releases}
DIR=${AILTER_INSTALL_DIR:-$HOME/.local/bin}

die() { echo "install: $*" >&2; exit 1; }

DEFAULT_STATUS_PORT=8786
STATUS_PORT=

# valid_port VALUE: an integer 1..65535; sets PORT_NORM to the value without leading zeros
valid_port() {
  case $1 in '' | *[!0-9]*) return 1 ;; esac
  PORT_NORM=$(printf '%s' "$1" | sed 's/^0*//')
  [ -n "$PORT_NORM" ] && [ ${#PORT_NORM} -le 5 ] && [ "$PORT_NORM" -le 65535 ]
}

if [ -n "${AILTER_STATUS_PORT:-}" ]; then
  valid_port "$AILTER_STATUS_PORT" || die "AILTER_STATUS_PORT must be an integer from 1 to 65535, got: $AILTER_STATUS_PORT"
fi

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
# The tray icon program ships in the Linux archives only (macOS has none)
have_tray=
if [ "$os" = linux ] && tar -tzf "$tmp/$name" | grep -qx -e ailter-tray -e ./ailter-tray; then
  tar -xzf "$tmp/$name" -C "$tmp" ailter-tray
  have_tray=1
fi
mkdir -p "$DIR"
DIR=$(cd "$DIR" && pwd)
install -m 755 "$tmp/ailter" "$DIR/ailter"
echo "Installed $DIR/ailter ($tag)"
if [ -n "$have_tray" ]; then
  install -m 755 "$tmp/ailter-tray" "$DIR/ailter-tray"
  echo "Installed $DIR/ailter-tray ($tag)"
fi

case ":$PATH:" in
  *":$DIR:"*) ;;
  *) echo "Note: $DIR is not in PATH; add it, e.g.: export PATH=\"\$PATH:$DIR\"" ;;
esac

LABEL=io.github.dv-proj.ailter
CFG_DIR=${XDG_CONFIG_HOME:-$HOME/.config}
CONFIG=$CFG_DIR/ailter/config.jsonc
UNIT=$CFG_DIR/systemd/user/ailter.service
PLIST=$HOME/Library/LaunchAgents/$LABEL.plist
DESKTOP=$CFG_DIR/autostart/ailter-tray.desktop
# LOGFILE: launchd writes the output of the agent there; "init -log" also puts it into the commented "log"
# example of the starter config and uses its directory as audit.path in the commented "audit" example.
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

# Creates the starter config (one entry per provider) when it is missing. An existing one is kept unless
# REPLACE_CONFIG=1 (decide_replace): then it is renamed with a date suffix first. The binary writes the file,
# so the content is the same on every OS.
REPLACE_CONFIG=
ensure_config() {
  if [ -e "$CONFIG" ] && [ -z "$REPLACE_CONFIG" ]; then return 0; fi
  mkdir -p "$(dirname "$CONFIG")" "$(dirname "$LOGFILE")" || return 1
  set -- init -config "$CONFIG" -log "$LOGFILE"
  if [ -n "$STATUS_PORT" ]; then set -- "$@" -status-port "$STATUS_PORT"; fi
  if [ -n "$REPLACE_CONFIG" ]; then set -- "$@" -replace-config; fi
  "$DIR/ailter" "$@" || return 1
  REPLACE_CONFIG= # replaced once, later calls only keep the new file
  chmod 600 "$CONFIG" 2>/dev/null || :
}

# Sets REPLACE_CONFIG=1 when the user wants an existing config replaced by the starter config.
decide_replace() {
  [ -e "$CONFIG" ] || return 0
  case ${AILTER_REPLACE_CONFIG:-} in
    1) REPLACE_CONFIG=1; return 0 ;;
    0) return 0 ;;
  esac
  if ( : </dev/tty ) 2>/dev/null; then
    printf 'A config already exists (%s).\nReplace it with the starter config (one entry per AI provider)? The old file is kept with a date suffix. [y/N] ' "$CONFIG" >/dev/tty
    ans=
    read -r ans </dev/tty || ans=
    case $ans in y | Y | yes | YES | Yes) REPLACE_CONFIG=1 ;; esac
  else
    echo "Note: $CONFIG already exists and is kept; to replace it with the starter config rerun with AILTER_REPLACE_CONFIG=1"
  fi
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
    echo "Description=AIlter filtering proxy"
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
  <dict>
    <key>SuccessfulExit</key>
    <false/>
  </dict>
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
    systemctl --user restart ailter || { warn "cannot restart the AIlter service"; return 0; }
  fi
  echo "Restarted the background service"
}

want_autostart() {
  case ${AILTER_AUTOSTART:-} in
    1) return 0 ;;
    0) return 1 ;;
  esac
  if ( : </dev/tty ) 2>/dev/null; then
    printf 'Run AIlter in the background at login (systemd user service / launchd agent)? [y/N] ' >/dev/tty
    ans=
    read -r ans </dev/tty || ans=
    case $ans in y | Y | yes | YES | Yes) return 0 ;; esac
    return 1
  fi
  echo "Note: to run AIlter in the background at login, rerun with AILTER_AUTOSTART=1 (see docs/MANUAL.md, Run in the background)"
  return 1
}

# A graphical session where a tray icon can show up: not on a headless host and not on WSL
# (WSLg sets DISPLAY, but the icon would not reach the Windows notification area).
tray_session() {
  [ "$os" = linux ] || return 1
  [ -n "${DISPLAY:-}${WAYLAND_DISPLAY:-}" ] || return 1
  case $(cat /proc/version 2>/dev/null) in *[Mm]icrosoft*) return 1 ;; esac
  return 0
}

# Quotes one argument for the Exec key of a desktop entry: always double-quoted; inside the quotes
# " ` $ \ get a backslash, then every backslash is doubled (string value rules); % is doubled.
desktop_arg() {
  printf '"%s"' "$(printf '%s' "$1" | sed -e 's/\\/\\\\\\\\/g' -e 's/"/\\\\"/g' -e 's/`/\\\\`/g' -e 's/\$/\\\\$/g' -e 's/%/%%/g')"
}

# Writes the autostart entry and (in a graphical session) starts the tray now, detached.
setup_tray() {
  exec_line=$(desktop_arg "$DIR/ailter-tray")
  [ -e "$CONFIG" ] && exec_line="$exec_line -config $(desktop_arg "$CONFIG")"
  mkdir -p "$(dirname "$DESKTOP")" || return 1
  {
    echo "[Desktop Entry]"
    echo "Type=Application"
    echo "Name=AIlter tray"
    echo "Comment=Status of the AIlter filtering proxy"
    printf '%s\n' "Exec=$exec_line" # not echo: dash would interpret the backslashes
    echo "Terminal=false"
    echo "X-GNOME-Autostart-enabled=true"
  } >"$DESKTOP" || return 1
  echo "Tray icon enabled at login: $DESKTOP"
  tray_session || return 0
  # an upgrade: the old tray goes first, or the new one would find the single-instance lock taken
  if command -v pkill >/dev/null 2>&1 && pkill -u "$(id -u)" -x ailter-tray >/dev/null 2>&1; then
    sleep 1
  fi
  if command -v setsid >/dev/null 2>&1; then
    if [ -e "$CONFIG" ]; then
      setsid "$DIR/ailter-tray" -config "$CONFIG" >/dev/null 2>&1 </dev/null &
    else
      setsid "$DIR/ailter-tray" >/dev/null 2>&1 </dev/null &
    fi
  elif [ -e "$CONFIG" ]; then
    nohup "$DIR/ailter-tray" -config "$CONFIG" >/dev/null 2>&1 </dev/null &
  else
    nohup "$DIR/ailter-tray" >/dev/null 2>&1 </dev/null &
  fi
  echo "Started the tray icon"
}

port_in_use() { # port_in_use PORT: true when something listens on it (best effort; false when unknown)
  if command -v ss >/dev/null 2>&1; then
    ss -ltn 2>/dev/null | awk -v p=":$1" 'NR > 1 { n = length($4); if (substr($4, n - length(p) + 1) == p) f = 1 } END { exit !f }'
  elif command -v nc >/dev/null 2>&1; then
    nc -z 127.0.0.1 "$1" >/dev/null 2>&1
  else
    return 1
  fi
}

# Decides about the status port; STATUS_PORT stays empty for No. AILTER_STATUS=0 is No, AILTER_STATUS=1 and
# AILTER_STATUS_PORT are Yes; otherwise the terminal is asked (default Yes, 3 tries for the port), and without a
# terminal the answer is Yes with the default port.
choose_status_port() {
  [ "${AILTER_STATUS:-}" = 0 ] && return 0
  if [ -n "${AILTER_STATUS_PORT:-}" ]; then
    valid_port "$AILTER_STATUS_PORT"
    STATUS_PORT=$PORT_NORM
  elif [ "${AILTER_STATUS:-}" = 1 ]; then
    STATUS_PORT=$DEFAULT_STATUS_PORT
  elif ( : </dev/tty ) 2>/dev/null; then
    printf 'Switch the status port on (127.0.0.1:%s; used by the tray icon, "ailter reload" and "ailter stop")? [Y/n] ' "$DEFAULT_STATUS_PORT" >/dev/tty
    ans=
    read -r ans </dev/tty || ans=
    case $ans in n | N | no | NO | No) return 0 ;; esac
    tries=0
    while [ "$tries" -lt 3 ]; do
      printf 'Status port [%s]: ' "$DEFAULT_STATUS_PORT" >/dev/tty
      ans=
      read -r ans </dev/tty || ans=
      if [ -z "$ans" ]; then
        STATUS_PORT=$DEFAULT_STATUS_PORT
        break
      fi
      if valid_port "$ans"; then
        STATUS_PORT=$PORT_NORM
        break
      fi
      echo "Not a port number (1..65535): $ans" >/dev/tty
      tries=$((tries + 1))
    done
    if [ -z "$STATUS_PORT" ]; then
      warn "no valid port entered, using $DEFAULT_STATUS_PORT"
      STATUS_PORT=$DEFAULT_STATUS_PORT
    fi
  else
    STATUS_PORT=$DEFAULT_STATUS_PORT
    echo "Note: the status port is switched on ($STATUS_PORT); to leave it off, rerun with AILTER_STATUS=0"
  fi
  if port_in_use "$STATUS_PORT"; then
    warn "port $STATUS_PORT on 127.0.0.1 is already in use; pick another one in the config (status_listen)"
  fi
}

# True when the config sets status_listen (a value, "off" included).
has_status_listen() {
  grep -q '"status_listen"[[:space:]]*:[[:space:]]*"' "$CONFIG" 2>/dev/null
}

want_tray() {
  case ${AILTER_TRAY:-} in
    1) return 0 ;;
    0) return 1 ;;
  esac
  tray_session || return 1 # headless or WSL: no question, no hint
  if ( : </dev/tty ) 2>/dev/null; then
    printf 'Show the AIlter icon in the system tray (starts at login)? [y/N] ' >/dev/tty
    ans=
    read -r ans </dev/tty || ans=
    case $ans in y | Y | yes | YES | Yes) return 0 ;; esac
    return 1
  fi
  echo "Note: to show the AIlter icon in the system tray, rerun with AILTER_TRAY=1"
  return 1
}

do_service=
if restart_service; then
  :
elif want_autostart; then
  do_service=1
fi

# Upgrade: an existing tray entry is refreshed and the tray restarted without asking.
tray_mode=
if [ -n "$have_tray" ]; then
  if [ -e "$DESKTOP" ]; then
    tray_mode=upgrade
  elif want_tray; then
    tray_mode=new
  fi
fi

# An existing config is replaced only on request; AILTER_REPLACE_CONFIG=1 replaces it without a service or the tray too.
if [ -n "$do_service" ] || [ "$tray_mode" = new ] || [ "${AILTER_REPLACE_CONFIG:-}" = 1 ]; then
  decide_replace
fi

# The starter config is written when it is missing or replaced: that is the moment to decide about the status port.
# It is independent of the tray icon: "ailter reload" and "ailter stop" use it too, and on WSL a Windows tray reads it.
# A plain install (no service, no tray) also leaves the config, so `ailter -name anthropic` works at once.
cfg_new=
if [ ! -e "$CONFIG" ] || [ -n "$REPLACE_CONFIG" ]; then
  cfg_new=1
  choose_status_port
fi
ensure_config || warn "cannot create $CONFIG; run: ailter init"

if [ -n "$do_service" ]; then
  if [ "$os" = darwin ]; then
    setup_launchd || warn "background service setup failed (the binary is installed); see docs/MANUAL.md, Run in the background"
  else
    setup_systemd || warn "background service setup failed (the binary is installed); see docs/MANUAL.md, Run in the background"
  fi
fi

if [ -n "$tray_mode" ]; then
  setup_tray || warn "tray setup failed (the binary is installed)"
fi

# An existing config is never edited: say how to switch the status port on when a service or the tray is set up now.
if [ -e "$CONFIG" ] && ! has_status_listen && { [ "$tray_mode" = new ] || { [ -z "$cfg_new" ] && [ -n "$do_service" ]; }; }; then
  echo "Note: the status port is off in $CONFIG, so the tray icon, \"ailter reload\" and \"ailter stop\" cannot reach AIlter."
  echo "Add \"status_listen\": \"127.0.0.1:${STATUS_PORT:-$DEFAULT_STATUS_PORT}\" inside \"_default\" and restart AIlter."
fi
