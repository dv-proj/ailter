#!/bin/sh
# Removes the ailter executable installed by install.sh (or placed in PATH by hand).
#   curl -fsSL https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/uninstall.sh | sh
# Env:
#   AILTER_INSTALL_DIR  directory to look in first (default: $HOME/.local/bin)
#   AILTER_AUTOSTART    not used: a background service (systemd user unit / launchd agent) made by install.sh
#                       is always stopped and removed when it exists
# Config, log and audit files are not touched: they are wherever config, log.path and audit.path point.
set -eu

DIR=${AILTER_INSTALL_DIR:-$HOME/.local/bin}

LABEL=io.github.dv-proj.ailter
UNIT=${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user/ailter.service
PLIST=$HOME/Library/LaunchAgents/$LABEL.plist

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

if [ -e "$DIR/ailter" ]; then
  target=$DIR/ailter
elif target=$(command -v ailter 2>/dev/null) && [ -n "$target" ]; then
  :
else
  echo "uninstall: ailter not found in $DIR or in PATH" >&2
  exit 1
fi

if rm -f "$target" 2>/dev/null; then
  echo "Removed $target"
else
  echo "uninstall: cannot remove $target; try: sudo rm $target" >&2
  exit 1
fi
