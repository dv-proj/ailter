# History

Key changes of ailter, newest first. Only changes that matter to users, installers, the config format or the architecture; small fixes are in the git log. The rule to add an entry is in [DEV-SPEC.md](DEV-SPEC.md).

## Unreleased

- A reload now applies the `network` block (`bind`, `proxy`, `ca_file`, `dial_timeout_ms`): a new outbound transport is swapped in, so changing `bind` no longer needs a restart. An unusable `network` block refuses the reload (400), the old one stays.
- Fix: the `network` settings (`bind`, `proxy`, `ca_file`, `dial_timeout_ms`) were built but never given to the proxy, which dialed the upstream through the default transport; with `bind` set to a missing interface the data still went out. They now apply (a missing or down interface gives 502, as the manual says).
- Windows: the installer (task `startmenu`, on by default) and `install.ps1` (`AILTER_START_MENU=0` skips it) add a Start menu shortcut "AIlter" that starts `ailter-tray.exe`; the uninstallers remove it.
- The tray menu has "Stop AIlter" (shown while AIlter answers and `status_shutdown` allows it, no confirmation) and "Launch AIlter", which replaces "Start proxy". Launch starts the background service when one is installed (`systemctl --user start ailter`, `schtasks /Run /TN ailter`, `launchctl kickstart`) and falls back to starting `ailter serve` directly; `-start` uses the same logic. Launch is hidden when `status_listen` is off.
- Stop a running AIlter through its status port: `POST /_ailter/shutdown` and `ailter stop [-config f] [-status addr]`. The new process-wide setting `status_shutdown` (default `true`, config key only, restart-only) forbids it with `false` (the endpoint answers 403); `GET /_ailter/status` reports it as `shutdown_allowed`. The process exits 0 after a graceful shutdown, so Task Scheduler, systemd (`Restart=on-failure`) and the launchd agent keep it stopped; the launchd plist written by `install.sh` now uses `KeepAlive` with `SuccessfulExit` false (before, `KeepAlive` true restarted it after a clean exit). The manual also gets a tip about `loginctl enable-linger`.
- The product name is spelled "AIlter" in all prose, user-visible text (tray header and tooltip, help text, error messages, systemd and Task Scheduler descriptions, installer prompts and texts) and docs; the new constant `vocab.ProductName` holds it. Executable, command, path, task, environment variable and JSON value names stay lowercase `ailter`. The error body message is now `AIlter: request blocked: ...` (the `type` is unchanged).
- Tool definitions are no longer scanned: the top-level `tools`, `functions`, `function_declarations` and `functionDeclarations` of a request pass unchanged. Redaction used to turn `2020-12` in a `$schema` URL or a number in a tool description into a placeholder, and the API answered 400 "input_schema: JSON schema is invalid". Messages, tool call arguments and results are scanned as before.
- A bare `ailter` (no arguments, or `serve` alone) now creates the starter config when the per-user file is missing, prints where, and runs it. Any flag, `-config` or `AILTER_CONFIG` keeps the old behavior (no file is created, the single default proxy on 127.0.0.1:8787 without a file). A failed create is only a warning.
- JSON syntax errors in the config now carry the line and column (`... at line 4, column 16 (file ...)`); the standard library only gave a byte offset. Unknown-field errors still name the field only.
- `install.sh` now always writes the starter config when it is missing (before, only together with the background service or the tray icon), so `ailter -name anthropic` works right after a plain install. An existing config is kept.
- `GET /_ailter/status` reports `config_loaded_at` (start time, then each successful reload) and `last_error` (text of the last refused reload, omitted when empty). The tray menu shows "Config loaded HH:MM:SS" and, after a refused reload, "Last error: ..."; `ailter status` prints both, so the user can tell whether "Reload config" worked. The status also has `host` (the machine name); the tray header and tooltip show "on <host>" and `ailter status` prints it, for an `ailter-tray -status` that watches another machine (`status_listen` stays loopback-only: use a tunnel or port forward).
- Config reload without a restart: `POST /_ailter/reload` on the status port and `ailter reload [-config f] [-status addr]`, plus a "Reload config" item in the tray menu. It re-reads the file the process started with and swaps the engine of every running config atomically (`allow`, `exclude`, `modules`, `custom`, `json`, `mode`, limits); counters stay. `listen`, `upstream`, `log`, `audit`, `status_listen` and the set of configs are reported as "restart needed" and keep their running values. An invalid file is refused (400) and the old rules stay. The endpoint accepts only `application/json` and refuses requests with an `Origin` header. No SIGHUP.
- The per-user config file is now `config.jsonc` (JSON with `//` and `/* */` comments). A `config.json` from an older install is not read and has to be renamed.
- Trailing commas before `}` or `]` are now accepted in the config (also with comments in between). In the starter config the `"modules": {` wrapper and its closing `},` are real lines with the entity lines commented out, so uncommenting a single entity works.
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
