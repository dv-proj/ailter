#!/bin/sh
# Removes the ailter executable installed by install.sh (or placed in PATH by hand).
#   curl -fsSL https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/uninstall.sh | sh
# Env:
#   AILTER_INSTALL_DIR  directory to look in first (default: $HOME/.local/bin)
# Config, log and audit files are not touched: they are wherever config, log.path and audit.path point.
set -eu

DIR=${AILTER_INSTALL_DIR:-$HOME/.local/bin}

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
