# History

Key changes of ailter, newest first. Only changes that matter to users, installers, the config format or the architecture; small fixes are in the git log. The rule to add an entry is in [DEV-SPEC.md](DEV-SPEC.md).

## Unreleased

- Config reload without a restart: `POST /_ailter/reload` on the status port and `ailter reload [-config f] [-status addr]`, plus a "Reload config" item in the tray menu. It re-reads the file the process started with and swaps the engine of every running config atomically (`allow`, `exclude`, `modules`, `custom`, `json`, `mode`, limits); counters stay. `listen`, `upstream`, `network`, `log`, `audit`, `status_listen` and the set of configs are reported as "restart needed" and keep their running values. An invalid file is refused (400) and the old rules stay. The endpoint accepts only `application/json` and refuses requests with an `Origin` header. No SIGHUP.
- The per-user config file is now `config.jsonc` (JSON with `//` and `/* */` comments; trailing commas are still rejected). A `config.json` from an older install is not read and has to be renamed.
- The starter config is JSON with comments: `_default` holds commented examples of `allow`, `exclude`, `modules` (every entity with its defaults, generated from the module catalogue), `custom`, `audit`, `max_body_mb` and `network`, and each provider entry has a `Clients:` comment.
- `-replace-config` for `ailter init` and `ailter install` (also in `install.sh`, `install.ps1` and the Inno installer): renames an existing config to `config.<YYYYMMDD-HHMMSS>.jsonc` and writes the starter config. Off by default.
- Entity and exclusion names are typed constants in code; default exclusions come from one table; `goconst` is enabled in the linter.
- Review fixes (no behavior change): typed `Mode`, audit outcomes, error kinds, actions, log level and format, proxy schemes and GOOS; the status port contract lives in one package (`internal/wire`) with a server-client round-trip test; defaults have one source; CLI, flag, env and program names come from `internal/vocab`; more linters (`exhaustive`, `goconst` with numbers, `gci`, `sloglint`, `unparam`, `nilerr`, `unconvert`, `usestdlibvars`).
- Go 1.27 is the minimum version.
- Development rules are in [DEV-SPEC.md](DEV-SPEC.md); `AGENTS.md` and `CLAUDE.md` point to them.

## v0.5.1

- Starter config with one named config per AI provider (OpenAI, Anthropic, Gemini, DeepSeek, Z.ai, Qwen, Moonshot, Kimi Code, Mistral, xAI, MiniMax, Qwen Coding Plan), ports counting up from 8787. The list is `internal/config/starter_providers.json`, embedded into the binary.
- `ailter init` creates the starter config on any OS; `install.sh` uses it, `ailter install` does the same on Windows.
- One build script, `scripts/build.sh`, shared by the Taskfile and the release workflow; nested `task build:*` tasks, archives in `build/dist/`.

## v0.5.0

- Named configs: top-level keys of the config file are config names, `_default` holds shared values; one process serves all of them, one port each (`-name` selects one).
- Status endpoint (`status_listen`, off by default) with `GET /_ailter/health` and `GET /_ailter/status`, and the `ailter-tray` program (notification-area icon for Windows and Linux).
- Per-user config path (`%APPDATA%\ailter` on Windows, `$XDG_CONFIG_HOME/ailter` or `~/.config/ailter` elsewhere), `ailter install`/`uninstall`/`status`, `install.sh`, `install.ps1` and the Windows installer.
- The repository moved to `github.com/dv-proj/ailter` with a clean history.
