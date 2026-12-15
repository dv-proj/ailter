# Ailter
[Русская версия](README.ru.md)

[![Go Tests](https://github.com/dv-proj/ailter/actions/workflows/go-test.yml/badge.svg)](https://github.com/dv-proj/ailter/actions/workflows/go-test.yml)
[![Release](https://img.shields.io/github/v/release/dv-proj/ailter)](https://github.com/dv-proj/ailter/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**A local proxy that keeps your secrets and personal data out of AI requests.**

Ailter sits between an AI coding agent (Claude Code, Codex CLI, Aider, OpenCode, Cline, your own script) and the provider's API. It swaps emails, phones, API keys, private keys, card numbers and other sensitive values for placeholders before the request leaves your machine, and puts the originals back into the answer. The model never sees the real values, and the agent keeps working as if nothing happened.

```
agent ──► AIlter (127.0.0.1:8787) ──► provider API
```

```
you write:         Mail ivan.petrov@example.com, call +7 916 123-45-67
the provider gets: Mail [EMAIL_1], call [PHONE_1]
you read:          the answer, with ivan.petrov@example.com and +7 916 123-45-67 back in place
```

- **Single binary**, no runtime, no administrator rights. Linux, macOS and Windows, `amd64` and `arm64`.
- **Nothing changes in the agent** except its base URL. The API key stays in the agent and passes through.
- **Safe to try**: `dry_run` mode forwards the original request and only logs what would have been hidden.
- **Streaming works**: placeholders split across SSE events are restored too (Anthropic Messages, OpenAI Chat Completions and Responses).
- **Your own rules**: names, companies and internal hosts through `custom` literals and patterns.
- **See it work**: an optional status page on a loopback port (health plus counters per upstream, off until you set `status_listen`) and an optional tray icon for Windows and Linux desktops that shows the same summary.

It finds API keys and tokens, private keys, `user:pass` in URLs, emails, phones, bank cards (Luhn), IBAN, IP addresses, Russian passport, SNILS and INN numbers, and the secrets in JSON fields such as `password` or `apiKey`. The full list is in the [manual](docs/MANUAL.md#entities).

## Install

Pick the line for your system. Both scripts download the release, check its SHA-256, install per user and, at the end, ask whether to run AIlter in the background at login (default: no).

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/install.ps1 | iex
```

**Linux and macOS:**

```bash
curl -fsSL https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/install.sh | sh
```

Set `AILTER_AUTOSTART=1` to say yes in advance, or `AILTER_AUTOSTART=0` to never be asked. The scripts also offer the tray icon (`AILTER_TRAY=1` or `0`) and, separately, the status port that the tray, `ailter reload` and `ailter stop` use (on by default; `AILTER_STATUS=0` leaves it off, `AILTER_STATUS_PORT=N` picks the port).

Other ways, each described in the manual:

- [Windows installer (`setup.exe`)](docs/MANUAL.md#installer-setupexe), with checkboxes for PATH and start at logon
- [Windows zip archive](docs/MANUAL.md#zip-archive)
- [Linux and macOS archive (`tar.gz`)](docs/MANUAL.md#archive-targz)
- [`go install` (any OS)](docs/MANUAL.md#go-any-os)
- [Build from a local checkout](docs/MANUAL.md#from-a-local-checkout)

Check it: `ailter version`.

## Quick start

```bash
ailter -name anthropic
```

This runs the starter config (one entry per provider, created by the installers or `ailter init`) and selects the `anthropic` entry. Flags such as `-upstream` and `-listen` apply to every config that is started, so combine them with `-name` or with a separate `-config` file. Without a per-user config, `ailter -upstream https://api.anthropic.com` starts a single proxy on `127.0.0.1:8787`. A bare `ailter` (no arguments) with no per-user config creates the starter config first and runs it.

Then point the agent at the proxy instead of the provider:

```bash
ANTHROPIC_BASE_URL=http://127.0.0.1:8788 claude
```

For other agents and providers (Codex CLI, Aider, Z.ai, OpenCode, Cline) see [Connect agents](docs/MANUAL.md#connect-agents). To run it in the background see [Run in the background](docs/MANUAL.md#run-in-the-background).

Not sure what it will hide? Try it on a file first, nothing is sent anywhere:

```bash
ailter scan -show notes.md
```

Or watch real traffic without changing it: `AILTER_MODE=dry_run ailter -name anthropic`, then read the log.

After you enable `status_listen` (for example `"status_listen": "127.0.0.1:8786"`), check that it runs and what it did so far:

```bash
curl http://127.0.0.1:8786/_ailter/status
```

The installers also offer a tray icon (`ailter-tray`) with the same summary: green when running, grey when stopped, amber in `dry_run`. See [Status port and tray icon](docs/MANUAL.md#status-port-and-tray-icon).

## Configuration

No config is needed to start. A config file is a JSON object of named configs, and one process serves all of them (one port each):

```json
{"default": {"upstream": "https://api.z.ai", "modules": {"token": "block"}}}
```

Settings come from, in order of priority: flags, environment, the config file, built-in defaults. The file is `-config`, then `AILTER_CONFIG`, then the per-user file (`%APPDATA%\ailter\config.jsonc` on Windows, `~/.config/ailter/config.jsonc` elsewhere). Run AIlter from a config file to get the status port and the tray icon; one AIlter per user is enough, put several upstreams in the same file.

| Flag | Env | Config field |
|---|---|---|
| `-config` | `AILTER_CONFIG` | - |
| `-listen` | `AILTER_LISTEN` | `listen` |
| `-upstream` | `AILTER_UPSTREAM` | `upstream` |
| `-mode` | `AILTER_MODE` | `mode` (`enforce` or `dry_run`) |
| `-log-level` | `AILTER_LOG_LEVEL` | `log.level` |
| `-status-listen` | `AILTER_STATUS_LISTEN` | `status_listen` (the status port, off by default) |

A detector is active only when it is listed in `modules`: `redact`, `block` (reject the request with 403) or `off`. Without a `modules` entry nothing is filtered (the starter config lists `email` and `token`; list the others you need). Validate a file with `ailter serve -check -config file.jsonc`, and see where every value comes from with `-explain`.

Everything else (examples, the entity table, custom names and hosts, several configs in one file, proxy and VPN, logs and audit, limits) starts at [Configuration in the manual](docs/MANUAL.md#configuration).

## Documentation

- [Manual](docs/MANUAL.md) ([по-русски](docs/MANUAL.ru.md)): installation, usage, configuration, uninstall, development, known issues.
- [FAQ](docs/FAQ.md) ([по-русски](docs/FAQ.ru.md)): which clients work through the proxy, checking Claude Code on Windows, reading the log.
- [Specification](docs/SPEC.md): the design, defaults and acceptance tests.

## Updating

Run the same install command again. A background service or logon task is kept and restarted with the new binary. Restart a manually started instance after an update; a config change can be applied with `ailter reload`. Other install methods: [Updating](docs/MANUAL.md#updating).

## Uninstall

Windows: Settings, Apps, AIlter (installer), or `uninstall.ps1`. Linux and macOS: `uninstall.sh`, which also stops and removes the background service. Your config and logs stay. All variants, including manual removal and `go install`: [Uninstall](docs/MANUAL.md#uninstall).

```bash
curl -fsSL https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/uninstall.sh | sh
```

## Development

Go 1.27, [Task](https://taskfile.dev) for common commands (`task --list`), tests with `-race`, `golangci-lint`, Windows tests from WSL, and releases by tag. A new entity is one Go file plus a catalogue entry. Details: [Development](docs/MANUAL.md#development).

## License

MIT, see [LICENSE](LICENSE).
