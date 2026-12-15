# Ailter manual
[Русская версия](MANUAL.ru.md) | [Back to the README](../README.md)

Local filtering proxy for AI coding agents and any other Anthropic- or OpenAI-compatible client (Claude Code, Codex CLI, Aider, OpenCode, Cline, your own scripts). It redacts personal data and secrets from request bodies before they leave the machine and restores the originals in responses.

```
client ──► AIlter (127.0.0.1:8787) ──► upstream API
```

The full design, defaults and acceptance tests are in [docs/SPEC.md](SPEC.md). This manual is the full user guide; the spec has the full detail.

## Contents

- [Installation](#installation)
  - [Windows](#windows)
    - [Installer (setup.exe)](#installer-setupexe)
    - [PowerShell script](#powershell-script)
    - [Zip archive](#zip-archive)
  - [Linux and macOS](#linux-and-macos)
    - [Script](#script)
    - [Archive (tar.gz)](#archive-targz)
  - [Go (any OS)](#go-any-os)
    - [Linux and macOS](#linux-and-macos-1)
    - [Windows](#windows-1)
    - [From a local checkout](#from-a-local-checkout)
  - [Updating](#updating)
  - [Check the installation](#check-the-installation)
- [Usage](#usage)
  - [Run in the foreground](#run-in-the-foreground)
    - [Windows](#windows-2)
    - [Linux and macOS](#linux-and-macos-2)
    - [Go (any OS)](#go-any-os-1)
    - [Dry run first](#dry-run-first)
  - [Connect agents](#connect-agents)
    - [Claude Code with a Claude subscription](#claude-code-with-a-claude-subscription)
    - [Claude Code with Z.ai GLM](#claude-code-with-zai-glm)
    - [ZCode with Z.ai GLM](#zcode-with-zai-glm)
  - [Run in the background](#run-in-the-background)
    - [Windows](#windows-3)
    - [Linux (systemd)](#linux-systemd)
    - [macOS (launchd)](#macos-launchd)
    - [Any OS without a service manager](#any-os-without-a-service-manager)
  - [Apply a config change](#apply-a-config-change)
  - [Commands and health check](#commands-and-health-check)
  - [Status port and tray icon](#status-port-and-tray-icon)
  - [Troubleshooting](#troubleshooting)
- [Configuration](#configuration)
  - [Basics](#basics)
  - [Starter config](#starter-config)
  - [Examples](#examples)
  - [Entities](#entities)
  - [Hiding private repositories and hosts](#hiding-private-repositories-and-hosts)
  - [Hiding names and companies](#hiding-names-and-companies)
  - [JSON requests](#json-requests)
  - [Several configs in one file](#several-configs-in-one-file)
  - [Proxy and VPN](#proxy-and-vpn)
    - [Windows](#windows-4)
    - [Linux and macOS](#linux-and-macos-3)
  - [Logs and audit](#logs-and-audit)
    - [Replacements file (`audit.replacements`)](#replacements-file-auditreplacements)
  - [Size and time limits](#size-and-time-limits)
  - [Errors](#errors)
- [Uninstall](#uninstall)
  - [Windows](#windows-5)
    - [Installer](#installer)
    - [PowerShell script](#powershell-script-1)
    - [Zip or Go install (manual)](#zip-or-go-install-manual)
  - [Linux and macOS](#linux-and-macos-4)
    - [Script](#script-1)
    - [Manual](#manual)
    - [Remove the background service](#remove-the-background-service)
  - [Go install (any OS)](#go-install-any-os)
  - [Config, log and audit files](#config-log-and-audit-files)
- [Known issues](#known-issues)
- [Limits](#limits)
- [Development](#development)
  - [Tools and tests](#tools-and-tests)
  - [Releases and versions](#releases-and-versions)
  - [Adding an entity (Go code)](#adding-an-entity-go-code)
- [License](#license)

## Installation

### Windows

#### Installer (setup.exe)

Releases are on the [GitHub releases](https://github.com/dv-proj/ailter/releases) page. Platforms: Linux, macOS and Windows, each for `amd64` and `arm64`. `SHA256SUMS.txt` in the release holds the checksums.

Download `ailter_<version>_windows_<arch>_setup.exe` (`amd64` or `arm64`) and run it. It installs per user (no administrator rights) into `%LOCALAPPDATA%\Programs\ailter`, can add the folder to the user PATH and, optionally, start `ailter` at logon (the same as `ailter install -now`). Re-run a newer installer to update (it stops the logon task first, so tick "Start AIlter at logon" again). Remove it in Settings → Apps → AIlter; this also removes the task and the PATH entry.

#### PowerShell script

The same without an installer window: downloads the zip for your architecture, verifies its checksum, unpacks it into `%LOCALAPPDATA%\ailter` and adds that folder to the user PATH (no administrator rights):

```powershell
irm https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/install.ps1 | iex
```

Environment: `AILTER_VERSION` (default: latest), `AILTER_INSTALL_DIR` (default `%LOCALAPPDATA%\ailter`), `AILTER_AUTOSTART` and `AILTER_BASE_URL` (release download base, default: the GitHub releases of the project), `AILTER_NO_PATH=1` to leave the user PATH untouched (also for `uninstall.ps1`). At the end the script asks "Run AIlter in the background at logon?" (default: no); answering yes runs `ailter install -now`. `AILTER_AUTOSTART=1` answers yes without asking (for example `$env:AILTER_AUTOSTART = 1` before the command), `AILTER_AUTOSTART=0` never asks. Without a console (no interactive session) it does not ask and prints a hint. Run it again to update: an existing logon task is removed for the update and registered again automatically.

#### Zip archive

Download `ailter_<version>_windows_<arch>.zip` from the releases page.

```powershell
Expand-Archive -Force ailter_<version>_windows_amd64.zip -DestinationPath $env:LOCALAPPDATA\ailter
$env:Path += ";$env:LOCALAPPDATA\ailter"      # current session; add the folder to the user PATH permanently
ailter help
ailter install -now                         # optional: start at logon, see "Run in the background"
```

### Linux and macOS

#### Script

Installs the latest release into `~/.local/bin` after verifying its checksum:

```bash
curl -fsSL https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/install.sh | sh
```

Environment: `AILTER_VERSION` (for example `1.2.0`, default: latest), `AILTER_INSTALL_DIR` (default `~/.local/bin`), `AILTER_AUTOSTART`, `AILTER_BASE_URL` (release download base, default: the GitHub releases of the project). If the directory is not in `PATH`, the script says so.

At the end the script asks "Run AIlter in the background at login (systemd user service / launchd agent)? [y/N]" (default: no). The answer is read from the terminal, so it works with `curl | sh`. Yes creates the service described in "Run in the background": a missing `~/.config/ailter/config.jsonc` (the starter config with one entry per provider, see "Starter config"; log in `~/.local/state/ailter/ailter.log` on Linux, `~/Library/Logs/ailter.log` on macOS; an existing config is never changed), the systemd user unit or the launchd agent with the absolute path of the installed binary, and starts it. `AILTER_AUTOSTART=1` answers yes without asking, `AILTER_AUTOSTART=0` never asks. Without a terminal the script does not ask and prints a hint. If systemd is not available for your user, it prints a warning and the installation still succeeds. When the service already exists, running the script again only restarts it with the new binary. Whatever the answer, the script also writes a missing starter config (an existing one is never changed; `AILTER_REPLACE_CONFIG=1` replaces it, see "Starter config"), so `ailter -name anthropic` works right after the installation.

#### Archive (tar.gz)

`ailter_<version>_<os>_<arch>.tar.gz`; `<os>` is `linux` or `darwin`.

```bash
tar -xzf ailter_<version>_linux_amd64.tar.gz
sudo install ailter /usr/local/bin/        # or any directory on your PATH
ailter help
```

- Linux: use the `linux` archive. Nothing else is needed.
- macOS: use the `darwin` archive (`arm64` for Apple silicon, `amd64` for Intel). If you downloaded it in a browser, macOS may refuse to run the binary. Remove the quarantine flag once: `xattr -d com.apple.quarantine ailter`. Files fetched with `curl` or the install script do not need this.

### Go (any OS)

Requires Go 1.27 or newer. One command installs the latest version from the repository (`@main` is the branch; use a release tag such as `@v0.5.1` to pin a version).

#### Linux and macOS

```bash
go install github.com/dv-proj/ailter/cmd/ailter@main   # installs to $(go env GOPATH)/bin, usually ~/go/bin
export PATH="$PATH:$(go env GOPATH)/bin"    # add to ~/.profile or ~/.zshrc once
ailter help
```

#### Windows

```powershell
go install github.com/dv-proj/ailter/cmd/ailter@main   # installs to %USERPROFILE%\go\bin
$env:Path += ";$(go env GOPATH)\bin"         # current session; add it to the user PATH permanently
ailter help
ailter install -now                      # optional: start at logon, see "Run in the background"
```

#### From a local checkout

```bash
git clone https://github.com/dv-proj/ailter.git && cd ailter && go install ./cmd/ailter
```

### Updating

| Installed with | Update |
|---|---|
| Windows installer | run a newer installer; tick "Start AIlter at logon" again |
| Windows PowerShell script | run the `install.ps1` command again (an existing logon task is restored) |
| Windows zip | unpack the new zip over the old files with `Expand-Archive -Force` (stop the running `ailter` first) |
| Linux / macOS script | run the `install.sh` command again |
| Linux / macOS archive | unpack the new archive and run `sudo install` again |
| `go install` | run the same `go install` command again |

After an update restart a background instance (see [Run in the background](#run-in-the-background)). A config change can be applied without a restart, see [Apply a config change](#apply-a-config-change).

### Check the installation

```bash
ailter help
ailter check-config                  # validates the per-user config if it exists, else the defaults; add -config file.jsonc for another file
```

## Usage

### Run in the foreground

The proxy runs in the terminal until you press Ctrl+C. Point the client at `http://127.0.0.1:8787/api/anthropic` instead of `https://api.z.ai/api/anthropic` (the path is kept, only the host is replaced). One process serves every config of a config file, so several providers can share one process (see [Several configs in one file](#several-configs-in-one-file)); with flags only, run one instance per provider on different ports.

Once the per-user config exists (the starter config), `ailter` loads it and every flag applies to all its configs: `-upstream` alone would point all of them at one upstream, and `-listen` would make the ports collide. Select one config with `-name <config>`, or use a separate file with `-config`. The examples below assume no per-user config, or use `-name`.

With the starter config, `-name zai` runs only the Z.ai entry (port 8791); without a per-user config use `ailter -upstream https://api.z.ai` (a flagged run never creates the config). A run without a config lists no entity in `modules`, so it filters nothing and warns about it; use the starter config or a file with `modules`.

#### Windows

```powershell
ailter -name zai
```

#### Linux and macOS

```bash
ailter -name zai
```

#### Go (any OS)

Without installing, from a local checkout of the repository:

```bash
go run ./cmd/ailter -name zai
```

#### Dry run first

Measure false positives on real traffic first, without changing anything that is sent. In `dry_run` the original body is forwarded; the log and the audit file show what would have been redacted or blocked.

```bash
AILTER_MODE=dry_run ailter -config ~/.config/ailter/config.jsonc      # Linux and macOS
```

```powershell
$env:AILTER_MODE = "dry_run"; ailter -config $env:APPDATA\ailter\config.jsonc   # Windows
```

### Connect agents

The agent only needs a different base URL; the API key stays in the agent and passes through unchanged. The starter config (see "Starter config") already has one config per provider below, so set the agent's base URL to `http://127.0.0.1:<port>` plus the usual path. With flags only, start one instance per upstream.

| Provider | Clients | Config (port) | Setting |
|---|---|---|---|
| OpenAI | Codex (API key), OpenCode, Continue, Aider | `openai` (8787) | Codex: `openai_base_url = "http://127.0.0.1:8787/v1"` in the user-level `~/.codex/config.toml`; others: base URL `http://127.0.0.1:8787/v1` (Aider: `OPENAI_API_BASE`) |
| Anthropic (Claude) | Claude Code, OpenCode, Cline, Aider | `anthropic` (8788) | `ANTHROPIC_BASE_URL=http://127.0.0.1:8788` |
| Google (Gemini) | Gemini CLI, OpenCode, Continue | `gemini` (8789) | `GOOGLE_GEMINI_BASE_URL=http://127.0.0.1:8789` with `GEMINI_API_KEY` |
| DeepSeek | OpenCode, Cline, Continue, Claude Code | `deepseek` (8790) | OpenAI-style `http://127.0.0.1:8790`; Claude Code `ANTHROPIC_BASE_URL=http://127.0.0.1:8790/anthropic` |
| Z.ai (GLM) | OpenCode, Kilo Code, Claude Code, ZCode | `zai` (8791) | Claude Code `ANTHROPIC_BASE_URL=http://127.0.0.1:8791/api/anthropic`; OpenAI-style `http://127.0.0.1:8791/api/coding/paas/v4` |
| Alibaba (Qwen) | Qwen Code, OpenCode, Continue, Claude Code | `qwen` (8792) | OpenAI-style `http://127.0.0.1:8792/compatible-mode/v1`; Anthropic-style `http://127.0.0.1:8792/apps/anthropic` |
| Moonshot AI (Kimi API) | OpenCode, Claude Code (Moonshot API, Kimi models) | `moonshot` (8793) | OpenAI-style `http://127.0.0.1:8793/v1`; Anthropic-style `http://127.0.0.1:8793/anthropic` |
| Moonshot AI (Kimi Code) | Kimi Code CLI, OpenCode, Claude Code | `kimi-code` (8794) | Anthropic-style `http://127.0.0.1:8794/coding/` (Claude Code: `ANTHROPIC_BASE_URL`); OpenAI-style `http://127.0.0.1:8794/coding/v1` |
| Mistral AI | OpenCode, Continue, Aider | `mistral` (8795) | OpenAI-style `http://127.0.0.1:8795/v1` |
| xAI (Grok) | OpenCode, Continue (Grok) | `xai` (8796) | OpenAI-style `http://127.0.0.1:8796/v1` |
| MiniMax | OpenCode, OpenAI-compatible clients, Claude Code | `minimax` (8797) | OpenAI-style `http://127.0.0.1:8797/v1`; Claude Code `ANTHROPIC_BASE_URL=http://127.0.0.1:8797/anthropic` |
| Alibaba (Qwen Coding Plan, its own key) | Qwen Code, Claude Code | `qwen-coding` (8798) | OpenAI-style `http://127.0.0.1:8798/v1`; Anthropic-style `http://127.0.0.1:8798/apps/anthropic` |

The starter entries use the global hosts. Several providers also have regional hosts (China, EU, US); put such a host into `upstream` of the entry yourself, from the vendor's documentation. Keys must match the host: a Qwen Coding Plan key works only on its own host, a Kimi Code key only on `api.kimi.ai`, and the Z.ai Coding Plan uses other paths on the same host (`/api/coding/paas/v4`). Aider, Cline, Continue and OpenCode have no entry of their own: point their provider at the entry of that provider (`OPENAI_API_BASE` and `ANTHROPIC_API_BASE` for Aider, the base URL field in the others). Limits: Codex with a ChatGPT login talks to the ChatGPT backend, not to the API host (`chatgpt_base_url` in `~/.codex/config.toml` only changes the login flow), and Gemini CLI uses `GOOGLE_GEMINI_BASE_URL` only with a `GEMINI_API_KEY` login: with a Google login or Vertex AI the proxy does not see the traffic. The hosts and paths come from vendors' documentation (December 2026) and were not tried against live accounts; check them if a request fails with 404 or 401.

```bash
# terminal 1: OpenAI upstream (same ports as in the starter config)
ailter -name openai
# terminal 2: Anthropic upstream (a second instance)
ailter -name anthropic

# terminal 3: run the agent through the proxy
OPENAI_BASE_URL=http://127.0.0.1:8787/v1 codex
ANTHROPIC_BASE_URL=http://127.0.0.1:8788 claude
```

Check a new setup with `AILTER_MODE=dry_run` first, then look at the log or audit file. Agents that send requests through their own cloud (for example IDE assistants with a vendor backend) cannot be filtered this way: the proxy only sees traffic that goes to it.

#### Claude Code with a Claude subscription

Claude Code CLI keeps the Claude account login (Pro, Max) when only `ANTHROPIC_BASE_URL` is set: requests go through the proxy, the subscription limits and billing stay. AIlter passes the `Authorization` and `anthropic-beta` headers unchanged, which is all the subscription login needs. Do not set `ANTHROPIC_API_KEY` or `ANTHROPIC_AUTH_TOKEN` for this: either one replaces the subscription with per-token billing.

Linux, macOS, WSL:

```bash
ANTHROPIC_BASE_URL=http://127.0.0.1:8788 claude
```

Windows (PowerShell):

```powershell
$env:ANTHROPIC_BASE_URL = "http://127.0.0.1:8788"; claude
```

To keep the setting, put it into `env` of `~/.claude/settings.json` (`%USERPROFILE%\.claude\settings.json` on Windows):

```json
{
  "env": {
    "ANTHROPIC_BASE_URL": "http://127.0.0.1:8788"
  }
}
```

Check the route: the `anthropic` counters in `/_ailter/status` (or the tray icon) grow with every request. Through a proxy Remote Control is off. Some checks still go straight to `api.anthropic.com`: the fast mode check and the WebFetch domain check (`skipWebFetchPreflight` turns the latter off); `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1` stops other background traffic.

The Claude desktop app does not work this way. Its Chat tab talks to the Anthropic cloud and the proxy does not see it. Its Code tab ignores `ANTHROPIC_BASE_URL` from `settings.json` and from the environment; a gateway there needs Developer, Configure Third-Party Inference (after Help, Troubleshooting, Enable Developer Mode), which expects an API key or a gateway token instead of the subscription and has not been tried with ailter.

#### Claude Code with Z.ai GLM

Claude Code works with GLM models through the Anthropic-style API of Z.ai. Through AIlter only the host part of `ANTHROPIC_BASE_URL` changes: `https://api.z.ai/api/anthropic` becomes `http://127.0.0.1:8791/api/anthropic` (the `zai` config of the starter file, upstream `https://api.z.ai`). The Z.ai key stays in Claude Code and passes through unchanged. With a GLM Coding Plan subscription use the API key from the "GLM Coding Plan" section of the Z.ai profile, not from the other section with API keys.

A separate settings directory keeps this setup apart from the regular Claude Code login. Example `~/.claude-glm/settings.json`:

```json
{
  "env": {
    "ANTHROPIC_AUTH_TOKEN": "<your Z.ai API key>",
    "ANTHROPIC_BASE_URL": "http://127.0.0.1:8791/api/anthropic",
    "ANTHROPIC_DEFAULT_HAIKU_MODEL": "glm-5.3-flash[1m]",
    "ANTHROPIC_DEFAULT_SONNET_MODEL": "glm-5.3[1m]",
    "ANTHROPIC_DEFAULT_OPUS_MODEL": "glm-5.4[1m]",
    "API_TIMEOUT_MS": "3000000"
  },
  "model": "sonnet"
}
```

Run it with that directory:

```bash
CLAUDE_CONFIG_DIR=$HOME/.claude-glm claude
```

Model names depend on your Z.ai plan; take them from the Z.ai documentation. Check the route: the `zai` counters in `/_ailter/status` (or the tray icon) grow with every request. If AIlter is not running, Claude Code fails with a connection error; to go direct again, set `ANTHROPIC_BASE_URL` back to `https://api.z.ai/api/anthropic`.

#### ZCode with Z.ai GLM

ZCode (the Z.ai coding client) reaches the proxy only through a custom provider with an API key. Its built-in Z.ai providers (Z.ai Coding Plan, Z.ai account login) keep their own address and bypass AIlter. Checked on Windows with AIlter running on the same machine.

1. Add a custom provider: name, for example `AIlter`; API format Anthropic Messages; Base URL `http://127.0.0.1:8791/api/anthropic`; API key: your Z.ai key. With a GLM Coding Plan subscription take the key from the "GLM Coding Plan" section of the Z.ai profile: the profile has two sections with API keys, and a key from the other section does not work with the Coding Plan.
2. Add a model to it: Model ID `glm-5.3` (without the `[1m]` suffix, which only Claude Code uses). Keep Input types at Text and leave Native web search off: that search does not go through the proxy.
3. Pick the model in the model menu and send a short request.

ZCode saves the provider in its `provider_config.json`, the entry looks like this:

```json
{
  "providerId": "new-provider",
  "providerName": "AIlter",
  "config": {
    "group": "standard-personal",
    "access": {"type": "api-key", "apiKey": "<your Z.ai API key>"},
    "api": {"type": "anthropic-messages", "baseUrl": "http://127.0.0.1:8791/api/anthropic"},
    "personalModelIds": ["glm-5.3"],
    "modelOrder": ["glm-5.3"]
  }
}
```

Check the route: the `zai` counters in `/_ailter/status` (or the tray icon) grow with every request. A 404 means a wrong Model ID or Base URL, a 401 means the key does not fit the path. When ZCode runs on Windows and AIlter in WSL, Windows reaches the WSL port only with localhost forwarding (`localhostForwarding=true` or `networkingMode=mirrored` under `[wsl2]` in `%USERPROFILE%\.wslconfig`); check it with `curl.exe -s http://127.0.0.1:8786/_ailter/health` from PowerShell.

### Run in the background

`ailter serve -config <file>` works on every OS. The built-in service commands exist only on Windows. On Linux and macOS the install script (`install.sh`) can create the service for you, see "Script" under Installation; otherwise you write a small service file by hand, as shown below. One service serves every config of the file (one port per config), so several upstreams need one file and one service, see "Several configs in one file".

#### Windows

```
ailter install [-config f] [-log f] [-now] [-status-port N] [-replace-config]   # register a Task Scheduler task "ailter" (and "ailter-tray" when the icon program is present)
ailter install -tray-only [-now]             # register only the tray icon task
ailter status [-config f]                    # installed / running / health check
ailter uninstall                             # stop and remove the tasks
```

`install` needs no administrator rights: it creates a per-user task that runs `ailter serve` at **logon** (not at boot), restarts it after a crash and has no time limit. Use `-now` to start it immediately. Run it from the final location of `ailter.exe`; moving the file later requires running `install` again.

- Config: `%APPDATA%\ailter\config.jsonc`; created only if missing (the starter config: one entry per provider, see "Starter config"; the `log` block is a commented example, so there is no `log.path` until you uncomment it), never overwritten. Adjust the entries there. `install` prints a note that the log of the background task is lost until `log.path` is set (Task Scheduler does not keep stderr).
- Log: none by default. The starter config has a commented `// "log": {"path": ...}` line with `%LOCALAPPDATA%\ailter\ailter.log` (`-log` changes the path in that example); uncomment it to get the file. It is rotated by size: 10 MB, 3 old files kept (`ailter.log.1` to `.3`); see `log.max_mb` and `log.keep`.
- Afterwards point agents at `http://127.0.0.1:8787` (plus the usual path), see the table above. `status` shows whether the task exists and runs and queries `/_ailter/health`; with the status port on it also prints "Config loaded HH:MM:SS" and the last refused reload ("Last error: ...").
- On other systems these commands print "install is only supported on Windows".

#### Linux (systemd)

A systemd user unit starts `ailter` when you log in and restarts it after a crash. Create the config first (`~/.config/ailter/config.jsonc`, with `upstream` and the rest), then create `~/.config/systemd/user/ailter.service`:

```ini
[Unit]
Description=ailter filtering proxy
After=network-online.target

[Service]
ExecStart=%h/.local/bin/ailter serve -config %h/.config/ailter/config.jsonc
Restart=on-failure
RestartSec=3

[Install]
WantedBy=default.target
```

`%h` is your home directory. systemd needs an absolute path to the binary. If `ailter` is elsewhere (for example `~/go/bin/ailter` after `go install`), change `ExecStart`.

```bash
systemctl --user daemon-reload
systemctl --user enable --now ailter      # start now and at every login
systemctl --user status ailter
journalctl --user -u ailter -f            # follow the log
systemctl --user restart ailter           # after an update, or a config change that `ailter reload` cannot apply
```

The service starts at login. To start it at boot without a login, run `loginctl enable-linger "$USER"` once.

> Tip: `loginctl enable-linger "$USER"` starts the service at boot, before any login. Run it once; it needs no root.

`Restart=on-failure` restarts the service after a crash, not after a clean exit, so `ailter stop` (see "Stop") leaves it stopped until the next `systemctl --user start ailter`.

Without `log.path` the log goes to stderr, which journald collects. With `log.path` set (for example `~/.local/state/ailter/ailter.log`) the log goes to that file.

#### macOS (launchd)

A launchd user agent starts `ailter` at login and restarts it after a crash. A clean exit (`ailter stop`) leaves it stopped; `launchctl kickstart` or the next login starts it again. Create the config first (`~/.config/ailter/config.jsonc`), then create `~/Library/LaunchAgents/io.github.dv-proj.ailter.plist`. launchd does not expand `~` or `$HOME`: replace `/Users/YOU` with your real home path everywhere.

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>io.github.dv-proj.ailter</string>
  <key>ProgramArguments</key>
  <array>
    <string>/Users/YOU/.local/bin/ailter</string>
    <string>serve</string>
    <string>-config</string>
    <string>/Users/YOU/.config/ailter/config.jsonc</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <dict>
    <key>SuccessfulExit</key>
    <false/>
  </dict>
  <key>StandardOutPath</key>
  <string>/Users/YOU/Library/Logs/ailter.log</string>
  <key>StandardErrorPath</key>
  <string>/Users/YOU/Library/Logs/ailter.log</string>
</dict>
</plist>
```

If the binary is elsewhere (for example `/Users/YOU/go/bin/ailter`), change the first `ProgramArguments` string.

```bash
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/io.github.dv-proj.ailter.plist   # load and start
launchctl print gui/$(id -u)/io.github.dv-proj.ailter                                    # state
launchctl kickstart -k gui/$(id -u)/io.github.dv-proj.ailter                             # restart after a config change
launchctl bootout gui/$(id -u)/io.github.dv-proj.ailter                                  # stop and unload
```

The agent starts at login. The log is `~/Library/Logs/ailter.log`. If `log.path` is set in the config, the log goes there instead, and the plist files only catch crash output.

#### Any OS without a service manager

Run it in the background from a shell and set `log.path`, because nothing collects stderr:

```bash
nohup ailter serve -config ~/.config/ailter/config.jsonc >/dev/null 2>&1 &
```

To start it at login, put that line in your shell profile (`~/.profile` or `~/.zshrc`). Do not start a second copy: when the service runs, `serve` from the same ports fails to bind (and, with `status_listen` set, refuses to start because the status port answers). Several upstreams belong in one config file, one process serves them all.

### Apply a config change

There are two ways: reload the running process (no restart, needs the status port) or restart it. Either way, first validate the file, so that a broken config never reaches the service:

```
ailter serve -check -config <file>
```

#### Reload without a restart

```
ailter reload [-config f] [-status addr]
```

`reload` asks the running AIlter, through its status port (see "Status port and tray icon"), to read the config file again. The address is `-status` (`host:port` or URL) or, without it, `status_listen` of the config found by the usual rules (`-config`, `AILTER_CONFIG`, the per-user file). If the status port is off, `reload` says so and exits with 2: set `status_listen` once and restart. The file that is read is the one the process started with, with the same flags and environment (`-listen`, `-mode`, `AILTER_MODE` and so on keep winning over the file).

What a reload applies, for every config that runs: `allow`, `exclude`, `modules`, `custom`, `json`, `mode`, `restore`, `placeholder`, `max_body_mb`, `scan_timeout_ms` and `cache_mb`. The engine is rebuilt and swapped in one step: requests in flight finish with the old rules, the next request uses the new ones, the counters of the status port keep running. The audit and log files stay open.

What needs a restart: `listen`, `upstream`, `log`, `audit`, `status_listen`, `status_shutdown`, and the set of configs (a config added to or removed from the file). A reload does not touch these and prints them, per config, with the field names (for example `zai: listen, log.level`); the running proxy keeps working with the old values. Only the engine part of the same config is applied.

If the new file is invalid, nothing changes: the old rules stay, `reload` prints the error (with the field name) and exits with 2. Exit codes: 0 applied (also when a restart is needed for some settings), 2 invalid config or status port off, 1 no answer from ailter. The tray has the same action, see "Tray icon".

The endpoint behind it is `POST /_ailter/reload` on the status port. It accepts only `Content-Type: application/json` and refuses any request that carries an `Origin` header (a web page cannot trigger a reload):

```bash
curl -X POST -H 'Content-Type: application/json' http://127.0.0.1:8786/_ailter/reload
# {"applied":["zai"],"restart_needed":[{"config":"zai","fields":["listen"]}]}
```

#### Stop

```
ailter stop [-config f] [-status addr]
```

`stop` asks the running AIlter, through its status port, to shut down: it finishes the requests in flight and exits with code 0. The address is found like for `reload`. Exit codes: 0 accepted (it is stopping), 2 refused (`status_shutdown` is `false`), status port off or invalid local config, 1 no answer. The endpoint is `POST /_ailter/shutdown` with the same guards as reload (`Content-Type: application/json`, no `Origin` header); it answers `202 {"status":"stopping"}`, or `403 {"error": ...}` when `status_shutdown` is `false`.

`status_shutdown` is a config setting, `true` by default, shared by all configs of the process like `status_listen`; a change needs a restart. Set it to `false` to forbid stopping through the status port (`GET /_ailter/status` then reports `"shutdown_allowed": false`).

Service managers: Windows Task Scheduler (restart on failure only), systemd (`Restart=on-failure`) and the launchd plist of this manual (`SuccessfulExit` false) all treat exit code 0 as a deliberate stop and do not restart AIlter. The service starts again at the next logon or start command.

#### Restart

A restart applies everything and restarts every config of the file (one process).

1. Restart:

   | Where it runs | Restart |
   |---|---|
   | Windows, Task Scheduler | `schtasks /End /TN ailter`, then `schtasks /Run /TN ailter` |
   | Linux, systemd | `systemctl --user restart ailter` (after editing `ailter.service` run `systemctl --user daemon-reload` first) |
   | macOS, launchd | `launchctl kickstart -k gui/$(id -u)/io.github.dv-proj.ailter` |
   | Any OS, started by hand or `nohup` | stop the process (Ctrl+C or `pkill -x ailter`) and start it again |

   On Windows do not use `ailter install -now` to restart: it re-registers the task but does not stop a running instance.

2. Check that it is up: `ailter status` (Windows), `systemctl --user status ailter` (Linux), `curl http://127.0.0.1:8787/_ailter/health` (any OS, use your `listen`). `ailter serve -explain` shows which value came from where.

Optional on Linux: add `ExecStartPre=%h/.local/bin/ailter serve -check -config %h/.config/ailter/config.jsonc` to the `[Service]` section, so systemd refuses to start the service with an invalid config.

### Commands and health check

```
ailter [serve] [-config f] [-listen addr] [-upstream url] [-mode enforce|dry_run] [-log-level l] [-name n] [-status-listen addr|off] [-check] [-explain]
ailter scan [-config f] [-name n] [-json] [-show] [file]     # redacted text to stdout, findings table to stderr
ailter check-config [-config f] [-name n]                    # validate; print the effective config with defaults
ailter init [-config f] [-log f] [-status-port N] [-replace-config]   # create the starter config if it is missing
ailter install [-config f] [-log f] [-now] [-tray-only] [-status-port N] [-replace-config]   # Windows: run at logon via Task Scheduler
ailter uninstall                                             # Windows: remove the logon tasks
ailter status [-config f]                                    # Windows: installed / running / health check
ailter reload [-config f] [-status addr]                     # apply the config file to the running AIlter (needs the status port)
ailter stop [-config f] [-status addr]                       # stop the running AIlter (needs the status port; see status_shutdown)
ailter version                                               # the version (also -version)
ailter help                                                  # all commands (also -h, --help)
```

- `scan` reads the file given after the flags, or stdin when there is no file or the file is `-` (so `ailter scan notes.md` also works in Windows PowerShell, where `<` is not available). It prints `entity  label  line:col  len  action` per finding. `-show` adds the original value (local-only output for tuning). `-json` treats the input as a request body.
- Exit codes: 0 ok, 1 runtime error (including a port that is already in use and `install`/`uninstall`/`status` on a non-Windows OS), 2 config or flag error, 3 (`scan` only) something would be blocked.
- Without a subcommand the program runs `serve`.
- `-check` validates the config together with the flags and environment exactly as `serve` would at start (including the regexes and the `network` block), prints `config ok` and exits with 0, or with 2 and the field name. It does not listen and does not open the log or audit files. Use it before a restart or as `ExecStartPre` in a service.
- `GET /_ailter/health` on a proxy port returns `200 {"status":"ok"}` and is never forwarded. The separate status port (next section) has the same path.

### Status port and tray icon

Every `ailter serve` process that runs from a config file (all configs of the file together) can also open one small **status port**. It is **off by default** in the program; the installers ask about it separately from the tray icon and suggest `127.0.0.1:8786` (Yes by default). It answers two GET paths, the POST paths `/_ailter/reload` and `/_ailter/shutdown` and nothing else:

| Path | Answer |
|---|---|
| `/_ailter/health` | `200 {"status":"ok"}` |
| `/_ailter/status` | JSON: `version`, `pid`, `host` (host name of the machine, empty when unknown), `started`, `uptime_s`, `shutdown_allowed`, `config_loaded_at` (when the config was last loaded successfully: start or the last good reload) and `last_error` (text of the last refused reload, absent when the last load worked) and, for every config, `name`, `listen`, `upstream` (a password in the URL is shown as `***`), `mode`, `requests`, `redacted`, `blocked`, `errors`, `last_request` |
| `POST /_ailter/reload` | reads the config file again, see "Apply a config change": JSON `applied` (config names) and `restart_needed` (`config`, `fields`); `400 {"error": ...}` when the new config is invalid |
| `POST /_ailter/shutdown` | stops AIlter, see "Stop": `202 {"status":"stopping"}`, or `403 {"error": ...}` when `status_shutdown` is `false` |

```bash
curl http://127.0.0.1:8786/_ailter/status
```

The counters start at zero when the process starts. `requests` counts requests with a body that were scanned, `redacted` the values that were replaced, `blocked` the requests rejected by a `block` action (403), `errors` the requests that failed in scanning or toward the upstream. Request content is never stored or shown.

The tray header and tooltip name the machine ("AIlter 1.0 on myhost: running"), because `ailter-tray -status` can watch an AIlter elsewhere. `status_listen` itself stays loopback-only, so that needs a tunnel or port forward (for example `ssh -L 8786:127.0.0.1:8786 host`, or WSL localhost forwarding).

Setting: `status_listen` in a config (also `-status-listen`, `AILTER_STATUS_LISTEN`), off by default. It must be a loopback address (`127.0.0.1`, `::1` or `localhost`) with a port, and must differ from every `listen`. `"off"` switches it off explicitly (useful in `_default`). The port is shared by all configs of the process, so set it once, best in `_default`; different values in two configs are a config error. Without `status_listen` there is no status port. `status_shutdown` (default `true`) decides whether `POST /_ailter/shutdown` and `ailter stop` may stop the process; it follows the same sharing rule and has no flag or environment variable. One `ailter` per user is expected: when another AIlter already answers on the status port, `serve` exits with code 1 and a message. If some other program holds the port, the proxy still starts and writes a warning.

To enable the monitor by hand, add the line to the config (then restart AIlter):

```json
{
  "_default": { "status_listen": "127.0.0.1:8786" }
}
```

#### Tray icon

`ailter-tray` is a separate small program that shows an icon in the notification area (Windows) or the system tray (Linux desktops) and polls the status port every 5 seconds:

- the icon is green when AIlter runs, grey when it does not answer, amber when some config is in `dry_run`;
- the tooltip is a one-line summary ("AIlter: 2 upstreams, 41 redacted");
- the menu lists every config (`name  listen -> upstream host  N req, M redacted`, blocked and errors only when not zero), then a line "Config loaded HH:MM:SS" (local time, with the date when it is not today; it shows that "Reload config" worked) and, only after a refused reload, "Last error: ..." (one line, the tooltip has the longer text), then "Open log", "Open config", "Reload config" (when running), "Stop AIlter" (when running and `status_shutdown` allows it), "Launch AIlter" (when stopped) and "Quit tray". "Reload config" does what `ailter reload` does and shows the result in the first line and the tooltip for 15 seconds ("reloaded", "reloaded, restart needed: zai: listen", "reload failed: ..."). "Stop AIlter" does what `ailter stop` does ("stop requested", "stop is disabled in the config (status_shutdown)", "stop failed: ..."); there is no confirmation. "Launch AIlter" starts the background service when there is one (`systemctl --user start ailter` on Linux, `schtasks /Run /TN ailter` on Windows, `launchctl kickstart gui/<uid>/io.github.dv-proj.ailter` on macOS) and starts `ailter serve` itself, detached and without a console window, when the service command fails; if both fail the first line says "launch failed: ...". It is hidden when `status_listen` is off, because the tray cannot tell whether AIlter runs. Quitting the tray never stops the proxy.

Flags: `-status` (URL or `host:port`, env `AILTER_STATUS_ADDR`; without it the address is taken from `status_listen` of the config, and `http://127.0.0.1:8786` is used only when no config is known), `-interval` (default `5s`), `-config`, `-log` (the log file to open; otherwise taken from the config), `-ailter` (path of `ailter`, default: next to the tray), `-start` (do what "Launch AIlter" does if nothing answers), `-debug-log` (a file for diagnostics: the tray is a GUI program without stderr), `-version`.

Where it is: the Windows zip and installers and the Linux `tar.gz` contain `ailter-tray`. There is no macOS build yet (the menu bar needs a native toolchain). Linux needs a desktop that shows tray icons (StatusNotifier: KDE, GNOME with the AppIndicator extension, XFCE, and so on). On a server, without `DISPLAY` or `WAYLAND_DISPLAY`, and in WSL the tray prints "no graphical session, nothing to do" and exits with 0, so it is safe to put in any autostart.

When the config exists and `status_listen` is off, the tray does not poll: the header reads "AIlter: status port is off (set status_listen in the config)", the icon is grey, and "Open config" still works.

WSL2: a Windows tray can stop an `ailter` that runs in WSL2 when localhost forwarding makes its status port reachable from Windows (see the ZCode note above); "Launch AIlter" always starts the Windows copy. This setup was not tested from the tray side.

How it is installed:

- **Status port question:** it is separate from the tray icon: the tray needs the status port, but so do `ailter reload` and `ailter stop`, so the installers ask it whenever they write the starter config (the config is missing, or replaced on request), with or without the tray, also on WSL and in a plain install (no service, no tray). The default answer is Yes. The scripts ask `Switch the status port on (127.0.0.1:8786; used by the tray icon, "ailter reload" and "ailter stop")? [Y/n]`, and after Yes `Status port [8786]:` (Enter means 8786). `AILTER_STATUS=1` answers Yes in advance (port 8786 or `AILTER_STATUS_PORT`), `AILTER_STATUS=0` never asks and leaves the port off, `AILTER_STATUS_PORT=N` implies Yes and answers the port. Without a terminal and without these variables the answer is Yes with 8786, and a note says so. The Windows installer has the task "statusport" (checked by default, independent of the tray and logon tasks); the wizard page "Status port" (default 8786) is shown when it is ticked. Silent installs take `/STATUSPORT=N`, and with `/TASKS=` the task must be listed (`/TASKS=statusport,...`), otherwise the port stays off. When neither the logon task nor the tray is ticked, the installer still creates the config (`ailter init`), and `install.ps1` does the same for a plain install. A new config gets `status_listen`; an existing config is never edited, a note with the exact line to add is printed instead.

- **Windows:** the installer has a checkbox "Show the AIlter icon in the notification area at logon". The PowerShell script asks the same question (`AILTER_TRAY=1` or `0` answers in advance; it is asked only when you did not choose to run AIlter at logon, because that choice registers the icon as well). `ailter install` registers a second logon task `ailter-tray` when `ailter-tray.exe` is next to `ailter.exe`; `ailter install -tray-only` registers only the icon. `ailter install ... -status-port N` creates a missing config with `"status_listen":"127.0.0.1:N"` (also with `-tray-only`); an existing config is not edited, the command prints the line to add. `ailter uninstall` removes both tasks, `ailter status` shows both. The tray task does not start the proxy: the task `ailter` does. Start menu: the installer has the checked task "Add the AIlter tray icon to the Start menu" (silent: `/TASKS=startmenu`; with `/TASKS` only the listed tasks run), `install.ps1` creates the same shortcut `AIlter` unless `AILTER_START_MENU=0`. It starts `ailter-tray.exe` without arguments, so the tray reads the config from the default path or `AILTER_CONFIG`; the shortcut is per user, and the uninstallers remove it.
- **Linux:** `install.sh` puts `ailter-tray` next to `ailter`. In a graphical session (not WSL) it asks "Show the AIlter icon in the system tray (starts at login)? [y/N]" (`AILTER_TRAY=1` or `0` answers in advance) and writes `~/.config/autostart/ailter-tray.desktop`. `uninstall.sh` removes the file and stops the tray.
- **By hand:** run `ailter-tray` (add `-start` if it should also launch AIlter when nothing answers). To start it at login, put it into your desktop's autostart.

### Troubleshooting

- Check that it runs: open `http://127.0.0.1:8787/_ailter/health` (use your `listen`), or the status port `http://127.0.0.1:8786/_ailter/health` if you enabled `status_listen` (or `curl` it). It must answer `200 {"status":"ok"}`. On Windows `ailter status` does this too.
- The port is already in use: another process (often a second `ailter`) holds `127.0.0.1:8787`. Stop it or set another `listen` (`-listen`).
- Exit code 2 at start: a config error. The message names the field (unknown field or invalid value). Run `ailter serve -check -config <file>` (it checks every config of the file).
- `403` with `ailter_blocked`: a module with action `block` matched. The message names the entity and the JSON path, never the value. Use `AILTER_MODE=dry_run` to see findings, or change the module action or `allow` list.
- `502` on every request with `network.bind` set: the bound interface is missing or down. This is the kill switch working as designed. Bring the interface up or remove `bind`.
- Where is the log: Windows, the `log.path` file (uncomment the `log` example in the starter config; without it the background task has no log). Linux with systemd, `journalctl --user -u ailter`, or the `log.path` file. macOS, `~/Library/Logs/ailter.log`, or the `log.path` file. In a terminal, stderr.
- Changes in the config have no effect: the file is read at start. Run `ailter reload` (needs the status port; it lists the settings that still need a restart), or restart the process or the service.

## Configuration

### Basics

Precedence: flag > environment > config file > built-in defaults. The file comes from `-config`, then `AILTER_CONFIG`, then the per-user file when it exists: `%APPDATA%\ailter\config.jsonc` on Windows, `~/.config/ailter/config.jsonc` on Linux and macOS (`$XDG_CONFIG_HOME/ailter/config.jsonc` when set). The installers, `ailter install`, `ailter status` and the tray use the same file. Without any file the defaults are used and the status port is off; only a bare `ailter` creates the per-user file (see "Starter config"). Unknown fields and any invalid value stop the process with exit code 2 and a message that names the field.

The file is a JSON object whose keys are config names, and each value holds the config fields (examples below). The reserved key `_default` holds values shared by all configs, see "Several configs in one file". The fields below are those inside one config.

The per-user file is named `config.jsonc` (JSON with comments, see below). With `-config` or `AILTER_CONFIG` any file name works.

The file may contain `//` line comments and `/* */` block comments; the loader strips them before parsing. Trailing commas before `}` or `]` are allowed (also with comments in between), and error line numbers stay correct.

| Flag | Env | Config field |
|---|---|---|
| `-config` | `AILTER_CONFIG` | - |
| `-listen` | `AILTER_LISTEN` | `listen` |
| `-upstream` | `AILTER_UPSTREAM` | `upstream` |
| `-mode` | `AILTER_MODE` | `mode` |
| `-log-level` | `AILTER_LOG_LEVEL` | `log.level` |
| `-status-listen` | `AILTER_STATUS_LISTEN` | `status_listen` (shared by all configs of the process; off by default) |

### Starter config

The installers create the per-user config (see "Basics" for the path) when it is missing and never overwrite it; `ailter init [-config f] [-log f] [-status-port N]` does the same by hand on any OS. A bare `ailter` or `ailter serve` (no flags or arguments) also creates the missing per-user config, without `log.path` and with the status port off, prints one line with its path to stderr and runs it; if the file cannot be created it prints a warning and goes on without a file. With any flag, with `-config` or with `AILTER_CONFIG` set, no file is created. The new file has one config per provider and, if you chose a status port, `status_listen` in `_default`. The `log` block is always commented: `// "log": {"path": ...}`, with the `-log` value as its path, else `ailter.log` in the default log directory (`-log` also sets the directory of the commented `audit` example). Until you uncomment it there is no `log.path`: a service logs to stderr (journald on Linux), and a Windows background task loses the log. `install.sh` and `ailter install` print a note about it.

The file is JSON with comments. It starts with a header comment. `_default` also holds commented-out examples of `log`, `allow`, `exclude`, `custom`, `audit` (`path`, `detail`, `"fingerprint": false`, `"replacements": false`), `max_body_mb` and `network`, and a live `"modules": {` ... `},` block, followed by the real key `"mode": "enforce"`; only `"email"` and `"token"` (`"action": "redact"`) are live lines, the other entities are commented and off until you uncomment them. The `modules` and `exclude` examples are generated from the module catalogue, so they list every entity (with its suggested action and params) and every exclusion; a new module appears there on its own. To switch an example on, remove the `// ` in front of its lines; the `modules` braces are already on, so uncomment only the entity lines you need (the last one may keep its comma). Each provider config has a comment line `Clients: ...` naming the agents that use it.

To get the starter config when a config already exists, replace it: `ailter init -replace-config` (and `ailter install -replace-config` on Windows) renames the old file to `config.YYYYMMDD-HHMMSS.jsonc` (the date and time of the replacement; `-N` is added before `.jsonc` if the name is taken) and writes the new one; nothing is deleted. The default is to keep the old config. `install.sh` and `install.ps1` ask for it when an existing config is found and a service or the tray icon is being set up for the first time (`AILTER_REPLACE_CONFIG=1` answers yes, `0` never asks), and the Windows installer has the unchecked task "Replace the existing config with the starter config" (silent: `/TASKS=replaceconfig`), shown only when a config exists. The ports of the table follow:

| Config | Listen | Upstream |
|---|---|---|
| `openai` | `127.0.0.1:8787` | `https://api.openai.com` |
| `anthropic` | `127.0.0.1:8788` | `https://api.anthropic.com` |
| `gemini` | `127.0.0.1:8789` | `https://generativelanguage.googleapis.com` |
| `deepseek` | `127.0.0.1:8790` | `https://api.deepseek.com` |
| `zai` | `127.0.0.1:8791` | `https://api.z.ai` |
| `qwen` | `127.0.0.1:8792` | `https://dashscope-intl.aliyuncs.com` |
| `moonshot` | `127.0.0.1:8793` | `https://api.moonshot.ai` |
| `kimi-code` | `127.0.0.1:8794` | `https://api.kimi.ai` |
| `mistral` | `127.0.0.1:8795` | `https://api.mistral.ai` |
| `xai` | `127.0.0.1:8796` | `https://api.x.ai` |
| `minimax` | `127.0.0.1:8797` | `https://api.minimax.io` |
| `qwen-coding` | `127.0.0.1:8798` | `https://coding-intl.dashscope.aliyuncs.com` |

The list comes from `internal/config/starter_providers.json` (embedded into the binary; edit it and rebuild to change the list). Ports count up from 8787 in the order of that file and skip the status port, so a status port inside this range moves the later entries by one. `serve` opens every entry, so delete the ones you do not use (an unused entry only holds a port). Add `modules`, `mode` and the rest per entry or in `_default`; see "Several configs in one file". Run `ailter serve -explain` to see the effective values.

### Examples

Minimal:

```json
{"default": {"upstream": "https://api.z.ai", "modules": {"token": "block"}}}
```

Typical:

```json
{
  "default": {
    "listen": "127.0.0.1:8787",
    "upstream": "https://api.z.ai",
    "allow": ["support@mycompany.com", "re:^\\+7 ?800"],
    "exclude": ["uuid", "hex_hash", "semver"],
    "modules": {
      "phone": {"action": "redact", "params": {"min_digits": 7}},
      "token": {"action": "block", "params": {"min_entropy": 3.2}},
      "ip": "off",
      "ru_inn": {"action": "redact", "params": {"require_context": false}}
    },
    "custom": [
      {"name": "client", "label": "CLIENT", "literals": ["Acme Corp", "Ivan Petrov"]},
      {"name": "project", "patterns": ["\\bPRJ-[0-9]{4}\\b"], "action": "block", "priority": 95}
    ],
    "audit": {"path": "/home/me/.local/state/ailter/audit", "detail": true}
  }
}
```

Run `ailter check-config -config file.jsonc` to see every field, where unlisted entities show the action `off`, with their params. The reference of fields, params and defaults is in spec sections 4 and 5.1 ([docs/SPEC.md](SPEC.md)); the `module_host` params (`hosts`, `except`) and the `install`, `uninstall` and `status` commands are described in this manual only.

An entity is active only when it is listed in `modules`: `"email": "redact"`, `"token": "block"`, or an object (`params`, `label` or `allow` mean `redact` unless `action` says otherwise). Unlisted entities are off, and `"name": "off"` turns a listed one off. An empty or missing `modules` enables no entity: nothing is filtered, and `-check`, `-explain`, the start log and a reload warn `no modules enabled, nothing is filtered: list entities in "modules" (for example "email": "redact") or add custom entities`. This holds for config files, runs with flags only, `scan` and a bare first run. `custom` entities count as active; the exclusions do not. The starter config lists `email` and keeps the other entities as commented lines.

### Entities

| Name | Label | Priority | Detects (suggested to list; none is on until listed) |
|---|---|---|---|
| `private_key` | PRIVATE_KEY | 100 | PEM private keys (without an END line: to the end of the string) |
| `url_creds` | CREDS | 95 | `user:pass` in `scheme://user:pass@host` |
| `token` | TOKEN | 90 / 10 | known API key formats, `key=value` secrets, `Bearer`/`Basic`, JSON secret keys; generic long-run templates at priority 10 |
| custom | upper(name) | 85 | `custom` literals and regexes |
| `email` | EMAIL | 80 | e-mail addresses |
| `iban` | IBAN | 75 | IBAN with mod-97 check |
| `card` | CARD | 70 | 13-19 digits with Luhn check |
| `module_host` | HOST | 65 | private hosts from `hosts` (domain + subdomains, `*.tld`); finds nothing until `hosts` is set |
| `ru_passport`, `ru_snils`, `ru_inn` | PASSPORT, SNILS, INN | 60 | Russian IDs with checksum and context words |
| `ip` | IP | 55 | public IPv4/IPv6 (private, loopback, documentation ranges are kept) |
| `phone` | PHONE | 20 | a run of at least `min_digits` (default 9) digits with separators (space, tab, `( ) , / \ _ + -`); the dot is not a separator, so `2026-12-15` and `+7 912.345.67.89` are not matched by default |

Overlaps are resolved by priority; the uncovered rest of a losing match is scanned again. Exclusions (`uuid`, `hex_hash` by default; `iso_date`, `semver` optional) and allow lists keep their span from lower-priority detectors. Names, addresses and company names are not detected automatically: use `custom` literals.

Actions: `redact` (replace with a placeholder such as `[PHONE_1]`, restore in the response), `block` (reject the request with 403), `off`.

### Hiding private repositories and hosts

`module_host` hides private host names in imports and manifests (`go.mod`, `package.json`, `requirements.txt`, `pom.xml`, `.npmrc`, git remotes). Only the host is replaced, the path stays, so the model still sees which packages live together. The same host always gets the same placeholder within a request, and the original is restored in responses (including tool-call arguments), so edits to `go.mod` keep working.

```json
{
  "default": {
    "modules": {
      "module_host": {"params": {
        "hosts": ["my-secret-place.xyz", "*.corp"],
        "except": ["pub.corp"]
      }}
    }
  }
}
```

| Entry | Hides |
|---|---|
| `"example.com"` or `"*.example.com"` | `example.com` and every subdomain |
| `"*.xyz"` | every host in the `.xyz` top-level domain |
| `except` | hosts (and their subdomains) that stay visible |

A bare name without a dot is rejected; write `*.tld` for a whole top-level domain. A wildcard TLD also hides public hosts in that zone, so list the ones you want to keep in `except`. Hosts are matched case-insensitively; a different case gets its own placeholder.

```
module gitlab.my-secret-place.xyz/team/app   ->   module [HOST_1]/team/app
GOPRIVATE=*.my-secret-place.xyz              ->   GOPRIVATE=*.[HOST_2]
```

Only ASCII (punycode) host names are supported. Names without a domain, such as a bare directory called `my-secret-place`, need a `custom` literal.

### Hiding names and companies

Names, addresses and company names are not detected automatically. Add them to `custom`: `literals` match the exact text (a space in a literal also matches a line break, several spaces or a no-break space), `patterns` are regular expressions (RE2).

```json
{
  "default": {
    "custom": [
      {"name": "company", "label": "COMPANY", "literals": ["Acme Corp", "ООО Ромашка"]},
      {"name": "author", "label": "AUTHOR", "literals": ["Иван Петров"], "patterns": ["Петров(?:а|у|ым|е)?"]}
    ]
  }
}
```

- It applies to any text in a request body, including the content of `.md` and `.txt` files that the agent reads and sends. The files on disk stay unchanged, and the originals are restored in the responses.
- Literals ignore case by default (`case_sensitive`: `false`) but match only the exact word form. For declined or inflected forms add a `pattern`, as `Петров(?:а|у|ым|е)?` above.
- Use a non-capturing group `(?:...)` in patterns. With a capture group `(...)` only the group is replaced, not the whole match.
- `\b` in RE2 knows only ASCII letters, so it does not work next to Cyrillic. Do not rely on it there.
- `"action": "block"` rejects a request that contains the value (403) instead of replacing it.
- Test it on your own text: `ailter scan -config <file> -show notes.md` (add `-name <name>` if the file has several configs). The exit code and the table show what would be found.

### JSON requests

Tool definitions are not scanned: the values of the top-level keys `tools`, `functions`, `function_declarations` and `functionDeclarations` go to the provider unchanged, because redacting a schema (a `$schema` date, a number in a description) makes the provider reject it; tool call arguments and results are scanned as usual. Strings are scanned one by one with these rules: values under `json.skip_keys` (`model`, `role`, `type`, `id`, `tool_use_id`, ...) in the request structure and base64/data-URI blobs are not touched (inside JSON that arrives as a string, such as the content of a file the agent read, `skip_keys` do not apply, so a phone under `id` is found there); values under secret keys (`password`, `apiKey`, `authorization`, ...) are redacted as a whole, even when they look like base64 (a name counts as secret also with a qualifier after the root, such as `secret_key`, `aws_secret_access_key` or `token_value`; `token_count` and `max_tokens` do not); a base64 blob that decodes to a PEM private key is redacted too; plain JSON integers of 10 or more digits (INN, phone, card) are scanned too and become strings when redacted; JSON embedded in strings (OpenAI `function.arguments`) is parsed and scanned. `thinking` and `signature` are opaque: sent and shown unchanged, never restored.

### Several configs in one file

One file can describe several proxies (for example one per upstream). Each top-level key is the name of a config, and the reserved key `_default` holds values shared by all of them. Every config has the same fields (see Basics). The file needs at least one config besides `_default`, and a name matches `^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`. Example:

```json
{
  "zai":    {"listen": "127.0.0.1:8787", "modules": {"token": "block"}},
  "openai": {"listen": "127.0.0.1:8788", "upstream": "https://api.openai.com"},
  "_default": {"upstream": "https://api.z.ai", "max_body_mb": 8, "log": {"path": "/home/me/.local/state/ailter/ailter.log"}}
}
```

- Precedence, lowest first: the built-in defaults, `_default`, the config's own keys, environment variables, flags.
- Objects are merged key by key (`modules.token` from `_default` and `modules.phone` from the config both apply). Scalars and arrays are replaced as a whole. A module written as a string and as an object replace each other.
- `ailter serve` starts every config in one process, one listener per config. `listen` must differ. `-name zai` starts only that config. Flags and environment variables apply to every started config, so use them together with `-name`.
- `scan` and `check-config` take one config: pass `-name` when the file has several. `status` checks the health of every config of the file.
- `ailter serve -explain` prints every effective value with its origin: `source code` (built-in default), `_default`, the config name, `env NAME` or `flag -name`. It also validates, like `-check`.

```
ailter serve -explain -config config.jsonc -name zai
```
```
[zai]
...
cache_mb = 64               (source code)
...
listen = "127.0.0.1:8787"   (zai)
...
max_body_mb = 8             (_default)
...
```

### Proxy and VPN

By default requests go out directly (or through `HTTP_PROXY`/`HTTPS_PROXY`/`NO_PROXY` if set). The `network` object changes that:

| Field | Default | Meaning |
|---|---|---|
| `network.proxy` | `"env"` | `"env"` uses the environment variables, `"none"` goes direct, or a URL: `http://`, `https://`, `socks5://`, `socks5h://` (`user:pass@` allowed; `socks5h` resolves names on the proxy side) |
| `network.bind` | `""` | interface name (`tun0`, `wg0`, `Ethernet 2`) or a local IP. All outbound connections leave from it |
| `network.ca_file` | `""` | extra PEM CA bundle for corporate TLS inspection, added to the system CAs |
| `network.dial_timeout_ms` | `10000` | connect timeout, at least 100 |

HTTP proxy with a login (a warning is logged if the proxy is not on this machine and uses plain `http://`):

```json
{"default": {"network": {"proxy": "http://user:password@proxy.example.com:3128"}}}
```

SSH tunnel as a SOCKS proxy: run `ssh -D 1080 user@server`, then

```json
{"default": {"network": {"proxy": "socks5h://127.0.0.1:1080"}}}
```

Corporate proxy from the environment, with the company root certificate:

```json
{"default": {"network": {"proxy": "env", "ca_file": "/etc/ssl/corp-root.pem"}}}
```

WireGuard or OpenVPN: if the VPN routes all traffic, AIlter needs no settings. `bind` is for split tunnels and hosts with several interfaces, and it works as a kill switch: the interface is looked up on every connection, so a reconnect with a new address is fine, but while the interface is missing or down, requests fail with 502 and never go out over the normal route.

```json
{"default": {"network": {"bind": "wg0"}}}
```

On public Wi-Fi use a VPN, or a proxy over `https://` or an SSH tunnel; avoid a plain `http://` proxy with a password. Host name lookups of the upstream use the system resolver; `socks5h` or a full-tunnel VPN keeps them off the local network.

`ailter check-config` shows the effective `network` block with credentials masked (`***`).

#### Windows

Use the adapter name from `ipconfig`, for example `"bind": "Ethernet 2"`, or the adapter's IP address.

#### Linux and macOS

Use the interface name from `ip link` (Linux) or `ifconfig` (macOS), for example `wg0`, `tun0` or `utun3`, or the interface's IP address.

### Logs and audit

By default the log goes to stderr. `log.path` writes it to a file instead (mode 0600, parent directory created, appended); the file is rotated by size: at `log.max_mb` (default 10) it is shifted to `<path>.1`, `.2`, ... up to `log.keep` files (default 3, range 1..20), the oldest is dropped. If the file cannot be opened the proxy exits with code 1.

```json
{"default": {"log": {"path": "/home/me/.local/state/ailter/ailter.log", "max_mb": 10, "keep": 3}}}
```

Messages and logs contain entity names and JSON paths, never values, with one opt-in exception described below. `audit.path` is a directory (created if missing) that holds the JSONL audit file `audit.jsonl` (mode 0600, rotated once at `audit.max_mb`). Before this change `audit.path` was the file itself: a path that is an existing regular file, or ends in `.jsonl`, `.json` or `.log`, is now a config error that asks for the directory; `audit.detail` adds one item per finding (`entity`, `ph`, `path`, `len`) and `audit.fingerprint` an 8-hex HMAC `fp` per value (random key per process). `ph` is the placeholder that was put into the request, for example `[PHONE_3]`; its numbering restarts with every request, so use `fp`, not `ph`, to link a value across requests. With `audit.replacements` on, `fp` is written even if `audit.fingerprint` is off.

The audit file is JSONL with one line per request and all its items. One row per item:

```bash
jq -r '.req as $r | .items[]? | [$r, .entity, .ph, .path, .len, .fp] | @tsv' audit/audit.jsonl
```

The `findings` field of the info line is a count per request, for example `findings=map[ip:1 phone:20 token:139]`. Agents resend the whole history with every turn, so the same values are counted again in each request; the numbers say how much was found in this request, not how many distinct values exist.

#### Replacements file (`audit.replacements`)

Warning: with `audit.replacements` the file holds the real secrets and personal data in clear text, the original values that AIlter replaced. This is the only place where AIlter writes a matched value to disk. Switch it on only to tune filters on your own traffic, keep the file private (mode 0600, do not put it in a synced or shared folder), delete it when you are done and never send it to anyone, including in a bug report.

`"replacements": true` in `audit` (default `false`, restart-only like all `audit.*`) writes every replacement to a second file in the audit directory: `<audit.path>/audit.replacements.jsonl`, next to `audit.jsonl`. It has the same rotation as the audit file (`audit.max_mb`, default 50, one rotated file `<path>.1`) and mode 0600. It needs `audit.path`; without it the start fails with a config error (exit 2). It implies `fp` in the audit items, so `audit.fingerprint` is not needed. When several configs share one `audit.path`, give the first one `fingerprint` or `replacements`: a later config that turns `replacements` on while the first has neither gets its own key, its `fp` codes do not match the audit file, and a warning is logged.

```json
{"default": {"audit": {"path": "/home/me/.local/state/ailter/audit", "detail": true, "replacements": true}}}
```

One line per replacement:

```
<HMAC>:<module>:<placeholder>:<value>
```

- `HMAC`: 8 hex characters, the HMAC-SHA256 of the value with a random key per process. It equals `fp` of the audit items (written when `audit.fingerprint` or `audit.replacements` is on), so the audit file tells where a value was (`path`, `len`, `ph`, `entity`) and this file tells what it was: `grep 9f2c1a0b audit/audit.replacements.jsonl`.
- `module`: the entity name (`token`, `phone`).
- `placeholder`: the exact text put into the request, for example `[PHONE_1]`. The numbering restarts with every request. A custom `placeholder` format may contain `:`, then the line is ambiguous; the value is always the last field.
- `value`: the original value on one line, with `\\`, `\n` and `\r` escaped, cut at 4096 bytes with `...`.

A (module, placeholder, value) triple is written once per process, because agents resend the history every turn. The file is written in `dry_run` too (what would be replaced) and for `block` actions.

```bash
tail -f ~/.local/state/ailter/audit/audit.replacements.jsonl
grep ':phone:' ~/.local/state/ailter/audit/audit.replacements.jsonl
```

Where the log is by default:

- Windows: none until `log.path` is set; the starter config suggests `%LOCALAPPDATA%\ailter\ailter.log` in a commented example.
- Linux with the systemd unit above: journald (`journalctl --user -u ailter`), unless `log.path` is set. Suggested file: `~/.local/state/ailter/ailter.log`.
- macOS with the launchd plist above: `~/Library/Logs/ailter.log`, unless `log.path` is set. Suggested file: `~/.local/state/ailter/ailter.log`.
- Foreground run on any OS: the terminal (stderr).

### Size and time limits

| Field | Default | Meaning |
|---|---|---|
| `max_body_mb` | `64` | largest request body, 1..1024 MB; a bigger one is rejected with 413 and nothing is forwarded. It is also the limit for restoring a JSON response (a bigger response is passed through unrestored, with a warning in the log) |
| `scan_timeout_ms` | `3000` | time budget to scan one request, at least 100; on timeout the request is rejected with 503 |
| `cache_mb` | `64` | cache of scan results; `0` turns it off |
| `json.embedded_depth` | `3` | how deep JSON found inside strings is parsed, 0..5 |

```json
{"default": {"max_body_mb": 128, "scan_timeout_ms": 5000}}
```

### Errors

Requests are fail-closed: a request body that cannot be read (400, `cannot read the request body`), a block, a scan timeout (503), a panic in a module (500), a compressed, multipart or non-UTF-8 body (415) or an oversize body (413) returns an Anthropic/OpenAI-compatible error and nothing is forwarded:

```json
{"type":"error","error":{"type":"ailter_blocked","message":"AIlter: request blocked: token at messages[3].content[0].text","entities":["token"]}}
```

## Uninstall

### Windows

#### Installer

Settings → Apps → AIlter → Uninstall (removes the files, the logon task and the PATH entry).

#### PowerShell script

Also for a zip unpacked into the default folder:

```powershell
irm https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/uninstall.ps1 | iex
```

It runs `ailter uninstall` (removes the logon task), deletes `%LOCALAPPDATA%\ailter` (`AILTER_INSTALL_DIR` changes it; the default log is there too) and removes the folder from the user PATH. For a custom `AILTER_INSTALL_DIR` it removes only `ailter.exe` and `ailter.log*` and keeps the folder (and its PATH entry) if other files are in it. The config in `%APPDATA%\ailter` stays.

#### Zip or Go install (manual)

Zip in another folder, or `go install`. Run these in PowerShell:

```powershell
ailter uninstall                                # stop and remove the Task Scheduler task
Remove-Item -Recurse $env:LOCALAPPDATA\ailter   # executable (zip install) and the default log
Remove-Item -Recurse $env:APPDATA\ailter        # config, optional
Remove-Item "$(go env GOPATH)\bin\ailter.exe"  # only if installed with go install
```

Also remove the folder from the user PATH if you added it.

### Linux and macOS

#### Script

```bash
curl -fsSL https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/uninstall.sh | sh
```

It removes `~/.local/bin/ailter` (`AILTER_INSTALL_DIR` changes the directory) or, failing that, the `ailter` found in `PATH`; for a system directory it prints the `sudo rm` command to run. If `install.sh` created a background service (a systemd user unit or a launchd agent), the script stops and removes it first; the config and logs stay.

#### Manual

`sudo rm /usr/local/bin/ailter` after a manual archive install, or `rm ~/.local/bin/ailter` after the script install.

#### Remove the background service

Do this first if you created a service file.

Linux (systemd):

```bash
systemctl --user disable --now ailter
rm ~/.config/systemd/user/ailter.service
systemctl --user daemon-reload
```

macOS (launchd):

```bash
launchctl bootout gui/$(id -u)/io.github.dv-proj.ailter
rm ~/Library/LaunchAgents/io.github.dv-proj.ailter.plist
```

### Go install (any OS)

`rm "$(go env GOPATH)/bin/ailter"` on Linux and macOS, `Remove-Item "$(go env GOPATH)\bin\ailter.exe"` on Windows.

### Config, log and audit files

Uninstalling does not remove your config, log, replacements and audit files (except the default Windows log, which `uninstall.ps1` deletes with its folder). They are where `config`, `log.path` and the `audit.path` directory (with the replacements file) point. Delete them by hand if you do not need them:

- Windows: `Remove-Item -Recurse $env:APPDATA\ailter` (config) and `Remove-Item -Recurse $env:LOCALAPPDATA\ailter` (default log).
- Linux and macOS: `rm -r ~/.config/ailter ~/.local/state/ailter`.
- macOS service log: `rm ~/Library/Logs/ailter.log`.

## Known issues

These are limits of the current version that are rare or hard to remove. Each one is deliberate or not yet fixed; none breaks a request.

- **Numbers come back as strings.** A JSON integer of 10 or more digits that was redacted goes upstream as a string (`"[PHONE_1]"`). The response restores the digits, but the field stays a string, so a tool that expects a number may get another type. `min_digits` does not apply to JSON numbers: an integer shorter than 10 digits is never scanned.
- **Unquoted `key=value` secrets.** `DB_PASSWORD=correct horse battery staple` (a value with spaces and no quotes) is cut at the first word or not found; a value shorter than 8 characters is not found. Quote the value or add a `custom` entity.
- **Base64 blobs.** A string of 256 or more base64 characters is skipped as a blob, except under a secret key or when it decodes to a PEM block. A secret that is base64-encoded in some other way (a token inside an encoded JSON file) is not found.
- **Console window of the background task (Windows).** The task made by `install` runs a console program. Task Scheduler marks the task hidden, which hides it in the Task Scheduler window, not the console, so a console window may stay open after logon. Closing that window stops the proxy. The task runs `ailter serve ... -hide-console` (a hidden flag that hides the console when the process owns it), so the window should disappear right after start; a short flash is still possible. Tasks made by older versions keep the console until you run `ailter install` again. This was not verified on every Windows version.
- **Version-like strings.** A four-part number such as `1.2.3.4` is read as an IP address when the `ip` module is on. The shared address space `100.64.0.0/10` is treated as private and kept.
- **Responses API streams.** Placeholders split across `delta` events of the OpenAI Responses API (Codex CLI) are restored. This was tested on recorded event shapes, not on a real client. Interleaved streams of the same event type share one buffer.
- **Tray icon.** It needs `status_listen` in the config, otherwise it shows that the status port is off. The icon and menu were checked only through unit tests and a cross-build, not yet on a real desktop. There is no tray for macOS. On Linux it needs a desktop environment with StatusNotifier support.

## Limits

Headers, URL path and query are not scanned or changed. There is no response-side detection, no forward/MITM mode and no fail-open option; a config change is applied by `ailter reload` (not `listen`, `upstream`, `log`, `audit`, `status_listen`) or a restart. See spec section 1.

## Development

### Tools and tests

Common commands are defined in `Taskfile.yml` and run with [Task](https://taskfile.dev) (`task --list` shows them all). Install it with any of:

```bash
go install github.com/go-task/task/v3/cmd/task@latest   # any OS with Go
brew install go-task/tap/go-task                         # macOS / Linux
winget install Task.Task                                 # Windows
sh -c "$(curl --location https://taskfile.dev/install.sh)" -- -d -b ~/.local/bin   # prebuilt binary, no Go
```

Or download a prebuilt binary from the [Task releases](https://github.com/go-task/task/releases).

To remove Task: `rm "$(go env GOPATH)/bin/task"`, `brew uninstall go-task` or `winget uninstall Task.Task`, depending on how it was installed.

```bash
task test           # go test ./...
task test:q         # same, prints only failures
task test:race      # with the race detector (as in CI)
task test:windows   # from WSL: run the tests as Windows processes
task check          # vet + lint + race tests (what CI checks)
```

Builds, the same as in the release (`scripts/build.sh`, also used by `.github/workflows/release.yml`): only binaries, in `build/<os>_<arch>/` (git-ignored). The version comes from the last git tag; `VERSION=1.2.3` overrides it. The tasks nest: all, then OS, then platform, then one binary.

```bash
task build:all                           # everything: Windows, Linux, macOS
task build:windows                       # one OS (also build:linux, build:macos)
task build:windows:amd64                 # one platform of the OS (amd64 or arm64)
task build:windows:amd64:ailter-tray     # one binary (ailter or ailter-tray; macOS has only ailter)
task build:list                          # os/arch targets
task build:clean                         # remove build/
```

Archives like the release ones (tar.gz, zip for Windows) go to `build/dist/` with a separate task that builds first: `task pack`, `task pack GOOS=linux`, `task pack GOOS=linux GOARCH=arm64` (`zip` or `python3` is needed for Windows).

The tray program exists for Windows and Linux only. The Windows installer is built from `build/windows_<arch>/` with Inno Setup 6 (see `installer/ailter.iss` for the `ISCC` command).

Without Task:

```bash
go vet ./... && go test ./...
go test ./internal/filter -run xxx -bench .
```

### Releases and versions

The version comes from a git tag `vX.Y.Z`, not from a branch name.

1. When a pull request is merged into `main`, the workflow `auto-version.yml` picks the version and pushes the tag:
   - a tag `vX.Y.Z` already on the last commit of the pull request (or on the merge commit) is used as is, no new tag is made;
   - otherwise the latest tag is raised by the label of the pull request: `release:major`, `release:minor`, or by default the patch number;
   - the label `release:skip` makes no tag.
2. The tag push starts `release.yml`. It tests, builds the archives and both Windows installers, and creates a draft release `vX.Y.Z` with `SHA256SUMS.txt`. Publish the draft by hand on GitHub; a published release is never touched again.
3. To release by hand, push a tag yourself (`git tag v1.2.0 && git push origin v1.2.0`), or start the workflow "Release" manually and give the version. Pushing the same tag again replaces the draft and its notes.

The release binaries carry the tag as their version: `ailter version`. A build by `go install ...@vX.Y.Z` reports the tag (`v0.5.1`); the release archives and installers report it without the `v` (`0.5.1`). A local build reports `dev`, or the nearest tag when it is built from a tagged commit.

The tag token is the repository secret `ACTIONS` (a personal token): tags pushed with the default `GITHUB_TOKEN` do not start other workflows.

### Adding an entity (Go code)

This is a source change for contributors: it needs Go and a rebuild of `ailter`, it is not a config option (for your own literals and patterns use `custom` in the config). Implement `filter.Module` (`Name`, `Find`; optionally `filter.Prefilter`) in `internal/modules/`, then add a `Spec` to the catalogue in `modules.go` (name, label, priority, normalization for allow lists, params struct with defaults, and `Doc`: one short line about what it detects). If the example params should differ from the defaults (for instance `module_host` has no hosts by default), set `ExampleParams`. The starter config picks the entity up on its own.

## License

MIT. See [LICENSE](../LICENSE).
