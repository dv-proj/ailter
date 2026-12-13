#!/bin/sh
# Removes the AIlter executable installed by install.sh (or placed in PATH by hand).
#   curl -fsSL https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/uninstall.sh | sh
# Env:
#   AILTER_INSTALL_DIR  directory to look in first (default: $HOME/.local/bin)
#   AILTER_AUTOSTART    not used: a background service (systemd user unit / launchd agent) made by install.sh
#                       is always stopped and removed when it exists; so is the tray icon (autostart entry,
#                       running ailter-tray, the ailter-tray binary next to ailter)
# Config, log and audit files are not touched: they are wherever config, log.path and audit.path point.
set -eu

DIR=${AILTER_INSTALL_DIR:-$HOME/.local/bin}

LABEL=io.github.dv-proj.ailter
UNIT=${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user/ailter.service
PLIST=$HOME/Library/LaunchAgents/$LABEL.plist
DESKTOP=${XDG_CONFIG_HOME:-$HOME/.config}/autostart/ailter-tray.desktop

if [ -e "$UNIT" ]; then
  if command -v systemctl >/dev/null 2>&1; then
    systemctl --user disable --now ailter >/dev/null 2>&1 || :
  fi
  if rm -f "$UNIT"; then
    echo "Removed $UNIT"
  else
    echo "uninstall: cannot remove $UNIT" >&2
  fi
  if command -v systemctl >/dev/null 2>&1; then
    systemctl --user daemon-reload >/dev/null 2>&1 || :
  fi
fi
if [ -e "$PLIST" ]; then
  if command -v launchctl >/dev/null 2>&1; then
    launchctl bootout "gui/$(id -u)/$LABEL" >/dev/null 2>&1 || :
  fi
  if rm -f "$PLIST"; then
    echo "Removed $PLIST"
  else
    echo "uninstall: cannot remove $PLIST" >&2
  fi
fi

if [ -e "$DESKTOP" ]; then
  if rm -f "$DESKTOP"; then
    echo "Removed $DESKTOP"
  else
    echo "uninstall: cannot remove $DESKTOP" >&2
  fi
fi
# best effort: only this user's tray, by exact process name
if command -v pkill >/dev/null 2>&1; then
  pkill -u "$(id -u)" -x ailter-tray >/dev/null 2>&1 || :
fi

if [ -e "$DIR/ailter" ]; then
  target=$DIR/ailter
elif target=$(command -v ailter 2>/dev/null) && [ -n "$target" ]; then
  :
else
  echo "uninstall: AIlter not found in $DIR or in PATH" >&2
  exit 1
fi

for tray in "$DIR/ailter-tray" "$(dirname "$target")/ailter-tray"; do
  if [ -e "$tray" ]; then
    if rm -f "$tray" 2>/dev/null; then
      echo "Removed $tray"
    else
      echo "uninstall: cannot remove $tray" >&2
    fi
  fi
done

if rm -f "$target" 2>/dev/null; then
  echo "Removed $target"
else
  echo "uninstall: cannot remove $target; try: sudo rm $target" >&2
  exit 1
fi
