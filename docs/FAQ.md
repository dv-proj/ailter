# FAQ

Questions that came up while setting AIlter up with AI agents. The proxy filters only the traffic that a client sends to it, so it is meant for console clients that let you change the API base URL (Claude Code CLI, Codex CLI, Aider and similar). Everything below was checked with the Claude Code console client (`claude`) on Windows against the `anthropic` config of the starter config; other clients and providers were not tried on live accounts.

The Russian translation is [FAQ.ru.md](FAQ.ru.md). The full guide is the [manual](MANUAL.md).

- [Which clients work through AIlter?](#which-clients-work-through-ailter)
- [How do I check Claude Code on Windows?](#how-do-i-check-claude-code-on-windows)
- [PowerShell prints the path to claude.exe and runs nothing](#powershell-prints-the-path-to-claudeexe-and-runs-nothing)
- [Does the Claude desktop app use the proxy?](#does-the-claude-desktop-app-use-the-proxy)
- [PowerShell says "claude" is not recognized](#powershell-says-claude-is-not-recognized)
- [Can Claude Code work with providers other than Anthropic?](#can-claude-code-work-with-providers-other-than-anthropic)
- [Why does the log say dry_run?](#why-does-the-log-say-dry_run)
- [Why is "blocked" empty in the log?](#why-is-blocked-empty-in-the-log)
- [Why are there so many findings in Claude Code requests?](#why-are-there-so-many-findings-in-claude-code-requests)
- [How do I see what AIlter replaced?](#how-do-i-see-what-ailter-replaced)

## Which clients work through AIlter?

Clients that run on your machine and send API requests to an address you can change: usually console clients and scripts. Point the client at the local port of a config instead of the provider host; the API key stays in the client. Clients that talk to their vendor's cloud (chat apps, IDE assistants with a vendor backend, cloud agent sessions) bypass the proxy. Ports and paths per provider are in [Connect agents](MANUAL.md#connect-agents).

## How do I check Claude Code on Windows?

1. Start the proxy with the Anthropic config (port 8788 in the starter config). For the first run use `dry_run`: the body is forwarded unchanged and the log shows what would be redacted.

   ```powershell
   $env:AILTER_MODE = "dry_run"; ailter -name anthropic
   ```

   If AIlter already runs at logon (`ailter install`), check it with `ailter status` instead.

2. Check that the port answers. The reply must be `{"status":"ok"}`.

   ```powershell
   curl.exe http://127.0.0.1:8788/_ailter/health
   ```

3. In a second PowerShell window run Claude Code through the proxy:

   ```powershell
   $env:ANTHROPIC_BASE_URL = "http://127.0.0.1:8788"; claude
   ```

4. Send a message. The AIlter window (or `%LOCALAPPDATA%\ailter\ailter.log` for the logon task) shows a `msg=request` line per request. A message with a fake value such as `test@example.com` adds a finding.

5. When the findings look right, restart AIlter without `dry_run` (see [Why does the log say dry_run?](#why-does-the-log-say-dry_run)).

To keep the base URL for new windows, save it for the user:

```powershell
setx ANTHROPIC_BASE_URL http://127.0.0.1:8788
```

## PowerShell prints the path to claude.exe and runs nothing

A quoted path is a string for PowerShell, so it is printed, not run. Use the call operator: `& "C:\path\to\claude.exe"`. A `claude.exe` under `C:\Program Files\WindowsApps\Claude_...` is the Claude desktop app from the Microsoft Store, not the Claude Code console client; see the next two questions.

## Does the Claude desktop app use the proxy?

The chat part does not: it talks to claude.ai directly and ignores `ANTHROPIC_BASE_URL`. Cloud Code sessions run on Anthropic servers and do not see your proxy either. Local sessions of the Code tab run Claude Code and read `env` from `%USERPROFILE%\.claude\settings.json`:

```json
{"env": {"ANTHROPIC_BASE_URL": "http://127.0.0.1:8788"}}
```

Whether the desktop app passes this value on, and whether it is used with a claude.ai subscription login, was not verified. Restart the app fully and look for requests in the AIlter log; if there are none but answers arrive, the traffic goes past the proxy. A Code session that runs in WSL reads `~/.claude/settings.json` inside WSL, and `127.0.0.1` there reaches a Windows AIlter only with mirrored WSL networking. Use the console client to be sure.

## PowerShell says "claude" is not recognized

The Claude Code console client is not installed, or its folder is not in PATH. Check for the file:

```powershell
Test-Path "$env:USERPROFILE\.local\bin\claude.exe"
```

If it is `False`, install the client (if script execution is blocked, run `Set-ExecutionPolicy -Scope Process Bypass` first):

```powershell
irm https://claude.ai/install.ps1 | iex
```

If the file exists but the command is still not found, add the folder to the user PATH and open a new window:

```powershell
[Environment]::SetEnvironmentVariable("Path", [Environment]::GetEnvironmentVariable("Path","User") + ";$env:USERPROFILE\.local\bin", "User")
```

## Can Claude Code work with providers other than Anthropic?

Yes, with providers that offer an Anthropic-compatible API: DeepSeek, Z.ai (GLM), Alibaba (Qwen), Moonshot (Kimi), MiniMax and others. Claude Code takes the base URL from `ANTHROPIC_BASE_URL` and the provider key from `ANTHROPIC_AUTH_TOKEN`; the model is chosen with `ANTHROPIC_MODEL` or as the provider's documentation says. Through AIlter, the base URL is the local port of that provider plus its Anthropic path, for example Z.ai:

```powershell
$env:ANTHROPIC_BASE_URL = "http://127.0.0.1:8791/api/anthropic"; claude
```

The ports and paths of every provider are in [Connect agents](MANUAL.md#connect-agents). Providers with only an OpenAI-style API (OpenAI, Mistral, xAI) cannot be used by Claude Code directly. Only the Anthropic config was checked on a live account.

## Why does the log say dry_run?

The default mode is `enforce`. `mode=dry_run` in the `ailter started` line comes from the `AILTER_MODE` variable, the `-mode` flag or `"mode"` in the config. `$env:AILTER_MODE = "dry_run"` stays set until the PowerShell window is closed, so every later `ailter` in that window runs in `dry_run`. See where the value comes from:

```powershell
ailter serve -name anthropic -explain
```

Then remove the source: `Remove-Item Env:AILTER_MODE` for the current window, `[Environment]::SetEnvironmentVariable("AILTER_MODE", $null, "User")` for a saved variable, or the `"mode"` line in `%APPDATA%\ailter\config.jsonc`. After a restart the log shows `mode=enforce` and no `dry_run: requests are forwarded UNFILTERED` warning.

## Why is "blocked" empty in the log?

`blocked` lists the entities with the `block` action that matched. Every listed entity has the `redact` action unless you set `block` (the `ailter started` line shows `email=redact/80` and so on for the entities that are on): the found values are replaced and the request goes on, so the line has `outcome=forwarded`, the counts in `findings` and `blocked=[]`. To reject a request instead, set the action of the module in the config and run `ailter reload`:

```jsonc
"anthropic": {
  "modules": {"token": "block"}
}
```

A blocked request gets 403 `ailter_blocked` and the log shows `outcome=blocked blocked=[token]`. With agents use `block` with care: Claude Code sends its whole context with every request, so a value in it blocks every request and the agent stops working. Agents usually keep `redact` and use `block` only for values that must never appear, such as `private_key`.

## Why are there so many findings in Claude Code requests?

Each request carries the system prompt and the context: CLAUDE.md, git status, the contents of files read so far. Emails from git, phone-like or INN-like numbers in code and tokens in configs are all found. Before switching to `enforce`, look at the values (local output only) and keep the needed ones with `allow` or `exclude`:

```powershell
ailter scan -show notes.md
```

## How do I see what AIlter replaced?

There are three levels, from safe to sensitive.

1. The counters. The info line of the log has `findings=map[ip:1 phone:20 token:139]`: how many values of each entity were found in this request. Agents resend the whole history with every turn, so the same values are counted again in the next request; the numbers are per request, not distinct values.

2. Where a value sits. The audit file with `detail` and `fingerprint` lists the entity, the placeholder (`ph`), the JSON path, the length and an 8-hex code (`fp`) of every finding, still without values:

   ```jsonc
   "audit": {"path": "/home/me/.local/state/ailter/audit", "detail": true, "fingerprint": true}
   ```

   The same `fp` means the same value within one process run (the placeholder numbering restarts with every request, so do not use `ph` for that). The file has one line per request; one row per finding:

   ```bash
   jq -r '.req as $r | .items[]? | [$r, .entity, .ph, .path, .len, .fp] | @tsv' /home/me/.local/state/ailter/audit/audit.jsonl
   ```

   To list the paths of one value:

   ```bash
   jq -r '.items[]? | select(.fp == "9f2c1a0b") | .path' /home/me/.local/state/ailter/audit/audit.jsonl
   ```

3. The values themselves. `audit.replacements` writes every replacement, with the original value in clear text, to a second file in the audit directory. It holds real secrets and personal data: switch it on only to tune filters, keep the file private, delete it afterwards and do not share it.

   ```jsonc
   "_default": {
     "audit": {"path": "/home/me/.local/state/ailter/audit", "detail": true, "replacements": true}
   }
   ```

   It is read at start, so restart AIlter. Then follow the file or search it:

   ```bash
   tail -f ~/.local/state/ailter/audit/audit.replacements.jsonl
   grep ':phone:' ~/.local/state/ailter/audit/audit.replacements.jsonl
   ```

   To clear a file while AIlter runs, truncate it, do not delete it: `: > ~/.local/state/ailter/audit/audit.replacements.jsonl`. On Linux a running AIlter keeps a deleted file open and goes on writing into it, so `rm` frees no space and the new data is invisible; on Windows the files cannot be deleted while AIlter runs. The same applies to `audit.jsonl` and the log.

   A line is `<HMAC>:<module>:<placeholder>:<value>`, for example `9f2c1a0b:phone:[PHONE_1]:+7 900 123-45-67`. The first field is the `fp` of the audit item (with `audit.replacements` on, `fp` is written even without `"fingerprint": true`), so you go from a path in the audit file to the value by its code:

   ```bash
   grep 9f2c1a0b ~/.local/state/ailter/audit/audit.replacements.jsonl
   ```

   Details are in [Logs and audit](MANUAL.md#logs-and-audit).

## The tray icon, "ailter reload" or "ailter stop" sees nothing, why?

All three talk to AIlter through the status port, and it is off unless `status_listen` is set. It stays off when the config was created by an older installer or without the port, or when you answered No to "Switch the status port on". The tray then shows "status port is off", and `ailter reload` and `ailter stop` exit with 2.

Add the key to `%APPDATA%\ailter\config.jsonc` (`~/.config/ailter/config.jsonc` on Linux and macOS), inside the existing `_default` block or as a new one:

```jsonc
"_default": { "status_listen": "127.0.0.1:8786" }
```

Restart AIlter, because a reload does not apply `status_listen`. Then check:

```bash
curl http://127.0.0.1:8786/_ailter/health
```

It must answer `200 {"status":"ok"}`. When the tray runs in Windows and AIlter in WSL2, Windows must reach the WSL2 port through localhost forwarding (see the WSL2 note in [Status port and tray icon](MANUAL.md#status-port-and-tray-icon)); check it from PowerShell:

```powershell
curl.exe -s http://127.0.0.1:8786/_ailter/health
```
