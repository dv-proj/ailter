# AIlter: sensitive-data filtering specification

Status: describes the implemented design (`cmd/ailter`, `internal/*`). The manual (docs/MANUAL.md) is the user guide; this spec is the reference for behaviour, fields and defaults. Sections 2, 14 and 15 are kept as history.

## 1. Goals and non-goals

Goals
- No sensitive value found by an enabled entity leaves the machine in a request body (enforce mode).
- The client sees original values in responses (restore), so the tool is transparent for the user.
- Few false positives in coding-agent traffic (coding-agent style: code, logs, diffs, tool calls).
- Stdlib only, a single binary, one JSON config file, deterministic output.

Non-goals (with reasons)
- **Headers, URL path and query are not scanned or changed.** `Authorization`/`x-api-key` must reach upstream unchanged, and LLM APIs carry no user content outside the body. This is documented as a limitation.
- No response-side detection (the model only sees redacted data; anything new it writes is its own).
- No forward/MITM proxy mode, one process serves every named config of the file (one listener each, see 4.1), no hot reload by signal; the engine-level settings are re-read on request (`ailter reload`, section 12.2), the rest needs a restart.
- No NER: person names, postal addresses and company names are not detected automatically. Use `custom` literals for known names (section 4.3).

## 2. Changes against the original code (summary, historical)

The "Now" column describes the code before this work.

| Area | Now | Spec |
|---|---|---|
| Config | `modules: {name: action}` only | string **or** object per module, `custom`, `allow`, `exclude`, `json`, `audit`, limits; unknown fields are an error |
| Unlisted modules | disabled when `modules` is non-empty | disabled always: an entity is active only when listed in `modules` (section 4.2) |
| Overlaps | leftmost-longest, losers dropped | priority-based, losers' uncovered parts re-scanned (section 5) |
| JSON | every literal scanned, nearest key only | key stack, skip keys, secret keys, base64/data-URI skip, embedded JSON (section 6) |
| Entities | phone, email, token, card | + private_key, url_creds, iban, ip, ru_inn, ru_snils, ru_passport, custom |
| Errors | `{"error":{"type":"ailter",...}}` | Anthropic/OpenAI-compatible shape, JSON path of the first block (section 8) |
| JSON response > 64 MiB | silently truncated by `LimitReader` (bug) | passed through unrestored, warning logged |
| Logs | counts per module | + request id, outcome, timings; optional JSONL audit; `dry_run` |

## 3. Architecture

```
cmd/ailter        flags, env, subcommands (serve | scan | check-config | init | install | uninstall | status | reload | stop | version | help)
internal/config      load, defaults, validation, effective config dump        (new)
internal/filter      engine, resolution, sessions, JSON walker, restorer, cache
internal/modules     built-in entities + custom-entity builder + exclusions
internal/audit       JSONL audit writer, value fingerprints                   (new)
internal/proxy       HTTP handling, fail-closed wrapper, error responses, health
internal/logfile     append-only log file writer (mode 0600) with size-based rotation
internal/netx        outbound HTTP transport: proxy, interface/IP bind, extra CA file
internal/status      status port handler: /_ailter/health, /_ailter/status (JSON), POST /_ailter/reload and POST /_ailter/shutdown
internal/wire        contract of the status port (paths, health body, JSON documents) shared by the proxy and the tray
internal/mode        run mode type (enforce | dry_run)
internal/platform    operating system names (typed GOOS)
internal/vocab       command line vocabulary: program, command, flag and environment variable names, log keys
internal/tray        tray logic: status polling, menu/tooltip text, launch plan, icons, headless check, single instance
cmd/ailter-tray      separate tray program (fyne.io/systray; Windows and Linux builds only; windowsgui on Windows)
```

Contracts (`internal/filter`):

```go
type Match struct {
    Start, End int  // half-open byte range
    Generic    bool // low-confidence template; ranked with the module's generic priority
    Pass       bool // keep this span unchanged; it still takes part in overlap resolution (a private IP keeps "phone" off it)
}
type Module interface { Name() string; Find(text string) []Match }
type Prefilter interface { MayMatch(text string) bool } // optional fast reject, must never give false negatives
type Action string // "redact" | "block" | "pass" (pass = internal, for allow-listed and excluded spans) | "off" (config only: the entity never becomes a rule)

type Rule struct {
    Mod             Module
    Label           string // placeholder label, e.g. "PHONE"
    Action          Action
    Priority        int // for Match.Generic == false
    GenericPriority int // for Match.Generic == true
    Allow           *AllowList
}
```

`modules` exposes `Build(name EntityName, params json.RawMessage) (filter.Module, error)` plus the catalogue `Catalogue() []Spec`, the one list of built-in entities. `EntityName` is a string type with a constant per entity. A `Spec` carries the defaults and the per-entity data:

```go
type Spec struct {
    Name            EntityName
    Label           string
    Action          filter.Action
    Priority        int
    GenericPriority int                 // 0 when the module has no generic templates
    Norm            func(string) string // allow-list normalization (nil = exact)
    Params          func() any          // pointer to a params struct with defaults (nil = no params)
    Doc             string              // one line: what the entity detects (shown in the starter config)
    ExampleParams   func() any          // params shown in the starter config instead of Params() (nil = defaults)
}
```

The starter config and its `exclude` examples are generated from the catalogue. The engine is built once and immutable, so it is safe for concurrent use. A `Session` is per request.

## 4. Configuration

### 4.1 Sources and precedence
Flag > environment > config file > built-in defaults. The config file comes from `-config`, then `AILTER_CONFIG`, then the per-user file if it exists (`%APPDATA%\ailter\config.jsonc` on Windows, `$XDG_CONFIG_HOME/ailter/config.jsonc` or `~/.config/ailter/config.jsonc` elsewhere); a bare start (no arguments, or `serve` alone) with no `AILTER_CONFIG` and no per-user file first creates it with the starter content (as `init`, status port off), prints one line to stderr and runs it; creation failure is a warning and the run goes on without a file. Without any file (a start with flags, `-config`, or `AILTER_CONFIG`), the built-in defaults are used and the status port is off (unless `-status-listen` or `AILTER_STATUS_LISTEN` is given). JSON is decoded with `DisallowUnknownFields`. Any validation error stops the process with exit code 2 and a message that names the field. Never start with a partially valid config. The file may contain `//` and `/* */` comments (stripped before decoding, line numbers preserved); trailing commas before `}` or `]` are allowed.

| Flag | Env | Config field |
|---|---|---|
| `-config` | `AILTER_CONFIG` | - |
| `-listen` | `AILTER_LISTEN` | `listen` |
| `-upstream` | `AILTER_UPSTREAM` | `upstream` |
| `-mode` | `AILTER_MODE` | `mode` |
| `-log-level` | `AILTER_LOG_LEVEL` | `log.level` |
| `-status-listen` | `AILTER_STATUS_LISTEN` | `status_listen` (shared by all configs of the process; off by default; `off` switches it off) |
| `-name` | - | - |
| `-check` | - | - |
| `-explain` | - | - |

Named configs. The file is an object of named configs (top-level key = name, value = the fields of 4.2); `_default` holds shared values and is not a config. Without a file the defaults form one config named `default`. Resulting precedence: built-in defaults < `_default` < the config's keys < environment < flags. Objects merge by key; scalars, arrays and string-vs-object module values replace. `serve` runs every config in one process with one listener each (`listen` values must differ); `-name` selects one. `scan` and `check-config` need `-name` when several exist; `status` checks every config. `-explain` is `-check` plus a list of every effective value with its origin (`source code`, `_default`, the config name, `env NAME`, `flag -name`).

### 4.2 Global fields

| Field | Type | Default | Notes |
|---|---|---|---|
| `listen` | string | `127.0.0.1:8787` | host must be loopback (`127.0.0.0/8`, `::1`, `localhost`) unless `allow_remote` |
| `status_listen` | string | `off` | process-wide status port (section 12.1); off unless set (installers suggest `127.0.0.1:8786`); `off` is also accepted; loopback `host:port` only, different from every `listen`; all configs that set it must agree. When another AIlter already answers on the address, `serve` exits with code 1; any other bind failure is a warning and the proxy still starts |
| `status_shutdown` | bool | `true` | process-wide: whether `POST /_ailter/shutdown` and `ailter stop` may stop the process (section 12.3); `false` makes the endpoint answer 403; all configs that set it must agree (like `status_listen`); restart-only; no flag or environment variable |
| `allow_remote` | bool | `false` | an open proxy on a LAN would let others use the client's API key |
| `upstream` | string (URL) | `https://api.z.ai` | needs a scheme and a host; plain `http` to a non-loopback host logs a warning |
| `mode` | `enforce`\|`dry_run` | `enforce` | section 9 |
| `restore` | bool | `true` | restore originals in responses |
| `placeholder` | string | `[{LABEL}_{N}]` | must contain `{LABEL}` and `{N}`; first and last byte must be ASCII punctuation; at most 16 other bytes |
| `max_body_mb` | int 1..1024 | `64` | request body limit; also the limit for restoring a JSON response |
| `scan_timeout_ms` | int ≥100 | `3000` | time budget to scan one request |
| `cache_mb` | int ≥0 | `64` | scan-result cache (section 11); `0` turns it off |
| `allow` | []string | `[]` | global allow list, applies to every entity (section 5.2) |
| `exclude` | []string | `["uuid","hex_hash"]` | built-in exclusions; also available: `iso_date`, `semver` |
| `json.skip_keys` | []string | see 6.2 | values under these keys are not scanned (top level structure only) |
| `json.secret_keys` | []string | see 6.2 | string values under these keys are redacted as a whole as `token` |
| `json.skip_base64_min` | int | `256` | `0` turns off skipping base64 blobs |
| `json.embedded_depth` | int 0..5 | `3` | parse JSON found inside strings |
| `log.level` | `debug`\|`info`\|`warn`\|`error` | `info` | |
| `log.format` | `text`\|`json` | `text` | slog handler |
| `log.path` | string | `""` (stderr) | log to this file only (mode 0600, parent directory created, append); if it cannot be opened the start fails with exit 1 |
| `log.max_mb` | int >= 1 | `10` | at this size, rotate: `<path>` -> `<path>.1` -> ... -> `<path>.<keep>` |
| `log.keep` | int 1..20 | `3` | number of rotated files kept; the oldest is dropped |
| `audit.path` | string | `""` (off) | DIRECTORY for the audit files (created if missing), holding `audit.jsonl` and, with `audit.replacements`, `audit.replacements.jsonl` (files mode 0600). A path that is an existing regular file, or ends in `.jsonl`, `.json` or `.log`, is a config error that asks for the directory |
| `audit.detail` | bool | `false` | write one item per finding (entity, placeholder, path, length) |
| `audit.fingerprint` | bool | `false` | add an 8-hex HMAC-SHA256 of each value; the key is random per process and never written anywhere |
| `audit.replacements` | bool | `false` | write every replacement, with the original value in clear text, to `<audit.path>/audit.replacements.jsonl` (section 9); needs `audit.path`, otherwise exit 2; implies `fp`; same rotation as the audit file, mode 0600; restart-only |
| `audit.max_mb` | int | `50` | at this size, rename the file to `<path>.1` (one generation is kept); also the rotation of the replacements file |
| `network.proxy` | string | `"env"` | `"env"`: `HTTP_PROXY`/`HTTPS_PROXY`/`NO_PROXY` of the environment; `"none"`: direct, environment ignored; or a URL with scheme `http`, `https`, `socks5` or `socks5h` (userinfo allowed). Credentials in `http://` to a non-loopback proxy log a warning |
| `network.bind` | string | `""` (off) | interface name (`tun0`, `wg0`, `Ethernet 2`) or a local IP; section 4.5 |
| `network.ca_file` | string | `""` | extra PEM CA bundle added to the system pool; must exist and parse at start |
| `network.dial_timeout_ms` | int ≥100 | `10000` | timeout of one outbound TCP dial (to the upstream or to the proxy) |
| `modules` | object | `{}` | `name → action` string or the object below. An entity is active only when it is listed: with `redact` or `block`, or as an object with `params`, `label` or `allow` (which means `redact` unless `action` says otherwise); `off` disables it. Empty or missing `modules` enables no entity (only `custom` entities and exclusions remain), in config files, flag-only runs, `scan` and the bare first run alike. `-check`, `-explain`, the start log and a reload then warn: `no modules enabled, nothing is filtered: list entities in "modules" (for example "email": "redact") or add custom entities`. Custom entities count as active; the exclusions (`uuid`, `hex_hash`) do not |
| `custom` | []object | `[]` | section 4.3 |

Module object (`modules.<name>`):

| Field | Type | Default | Notes |
|---|---|---|---|
| `action` | `redact`\|`block`\|`off` | `redact` | `off`: the module is not registered at all |
| `priority` | int 1..999 | catalogue | for `token`, sets the known-format priority; generic templates always use 10 |
| `label` | string `^[A-Z][A-Z0-9_]{0,15}$` | catalogue | unique among enabled entities; a custom label equal to a built-in label is a duplicate-label error only when that built-in is listed |
| `allow` | []string | `[]` | per-entity allow list |
| `params` | object | `{}` | entity-specific (catalogue); the module validates it, and unknown params are an error |

### 4.3 Custom entities (`custom[]`)

| Field | Type | Default | Notes |
|---|---|---|---|
| `name` | string `^[a-z][a-z0-9_]{1,30}$` | required | unique, must not be a built-in name |
| `label` | string | `upper(name)` | |
| `action` | `redact`\|`block`\|`off` | `redact` | |
| `priority` | int | `85` | |
| `literals` | []string | `[]` | combined into one regex of `QuoteMeta` alternatives, longest first; `\b` is added at an end only when the literal starts/ends with a word char |
| `case_sensitive` | bool | `false` | literals only |
| `patterns` | []string | `[]` | RE2; if there is a capture group 1, only that group is reported (current `regexModule` rule) |
| `allow` | []string | `[]` | |

At least one of `literals`/`patterns` is required. A compile error stops startup. A custom regex that matches the empty string is rejected.

### 4.4 Examples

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

### 4.5 Outbound network (`network`)

One `http.Transport` (package `internal/netx`) carries every upstream request. `network` is checked at start, and an invalid value is a config error (exit 2) that names the field. Credentials never appear in errors, logs or `check-config` (shown as `***`).

- Proxy: with `socks5` and `socks5h` the proxy resolves the target host name; with `http`/`https` the proxy gets `CONNECT` for https upstreams.
- `bind`: every outbound dial (to the upstream, or to the proxy when one is used) uses the bound address as its source. An interface name is looked up on **every** dial, so a VPN reconnect with a new address works. A missing or down interface, or one without a usable address (link-local and, except for a loopback interface, loopback addresses are skipped), fails the dial and the client gets 502: this is a kill switch, there is no fallback to an unbound dial. The address of the same family as the target is preferred. A missing interface at start is only a warning, because the VPN may come up later.
- The system resolver looks up the upstream host name without binding. To keep name lookups off the physical network, use a `socks5h` proxy or a VPN that routes all traffic.

## 5. Detection and resolution

### 5.1 Entity catalogue

All defaults are `redact` except where stated. "Context" means a case-insensitive keyword that ends at most 40 bytes before the match start.

| Name | Label | Prio | Detection | Validation | Params (default) |
|---|---|---|---|---|---|
| `private_key` | PRIVATE_KEY | 100 | `-----BEGIN [A-Z0-9 ]*PRIVATE KEY( BLOCK)?-----` up to the matching `-----END …-----`; without an END line, up to the end of the string (fail-closed) | - | - |
| `url_creds` | CREDS | 95 | userinfo in `scheme://user:pass@host` (group 1 = `user:pass`) | password part not empty | - |
| `token` | TOKEN | 90 / 10 | known formats (5.1.1), key=value, `Bearer`/`Basic` values, JSON secret keys (6.2); generic templates at prio 10 | generic only: entropy, identifier shape (5.4) | `generic` (true), `min_entropy` (3.0), `min_caps_len` (20), `min_mixed_len` (32), `min_alnum_len` (20), `key_min_len` (4) |
| custom | upper(name) | 85 | section 4.3 | - | - |
| `email` | EMAIL | 80 | current regex | - | - |
| `iban` | IBAN | 75 | `\b[A-Z]{2}\d{2}(?: ?[A-Z0-9]{4}){2,7}(?: ?[A-Z0-9]{1,4})?\b` | length 15-34 without spaces, mod-97 = 1 | - |
| `card` | CARD | 70 | current regex | Luhn, 13-19 digits | - |
| `ru_passport` | PASSPORT | 60 | `\b\d{2} ?\d{2} ?\d{6}\b` | context `паспорт`, `passport`, `серия` | `require_context` (true), `context` (list) |
| `ru_snils` | SNILS | 60 | `\b\d{3}-?\d{3}-?\d{3}[ -]?\d{2}\b` | SNILS checksum; context `снилс`, `snils` | same |
| `ru_inn` | INN | 60 | `\b(\d{10}\|\d{12})\b` | INN checksum (10 or 12); context `инн`, `inn` | same |
| `module_host` | HOST | 65 | private host names from `hosts` (domain and subdomains, `*.tld`); only the host is replaced, the path stays; finds nothing until `hosts` is set | - | `hosts` ([]), `except` ([], hosts that stay visible) |
| `ip` | IP | 55 | IPv4 dotted quad; IPv6 candidates `[0-9A-Fa-f:]{3,39}` with ≥2 colons | `netip.ParseAddr`; private, loopback, link-local, unspecified and documentation ranges get `pass` | `skip_private` (true), `v6` (true) |
| exclusions | - | 50 | `uuid`, `hex_hash` (`\b[0-9a-f]{40}\b`, `\b[0-9a-f]{64}\b`), `iso_date` (`\d{4}-\d{2}-\d{2}([T ]\d{2}:\d{2}(:\d{2})?)?`), `semver` (`\bv\d+\.\d+\.\d+\b`) | - | action `pass` |
| `phone` | PHONE | 20 | a run of digits with separators (space, tab, `(`, `)`, `,`, `/`, `\`, `_`, `+`, `-`; the dot is not a separator, so `2026-12-15` and `+7 912.345.67.89` are not matched by default) | ≥ `min_digits` digits | `min_digits` (9), `max_digits` (0 = no limit) |

Why RU IDs need context: without it, a random 10-digit number passes the INN checksum about once in ten tries, so mobile numbers would get the label INN. Without context, these numbers are still redacted as `phone`, so nothing leaks. They only lose the better label.

Left out on purpose: person names and addresses (no reliable stdlib method; use `custom.literals`), dates of birth, MAC addresses, crypto wallets, foreign national IDs (rare for this user base; use `custom.patterns`), UUIDs and git hashes (not sensitive, excluded by default).

#### 5.1.1 Token known formats (priority 90)
Current list (AWS `AKIA…`, GitHub `gh[pousr]_`, `github_pat_`, `sk-` incl. `sk-ant-`, Slack `xox?-`, JWT, Z.ai `hex32.alnum16`), plus:
`AIza[0-9A-Za-z_-]{35}` (Google API), `ya29\.[0-9A-Za-z_-]{20,}` (Google OAuth), `[rs]k_(live|test)_[0-9A-Za-z]{16,}` (Stripe), `glpat-[A-Za-z0-9_-]{20,}`, `npm_[A-Za-z0-9]{36}`, `hf_[A-Za-z0-9]{30,}`, `\d{8,10}:[A-Za-z0-9_-]{35}` (Telegram bot), `y[0-3]_[A-Za-z0-9_-]{30,}` and `AQVN[A-Za-z0-9_-]{35,}` (Yandex), `t1\.[A-Za-z0-9_-]{50,}` (Yandex IAM), `AccountKey=([A-Za-z0-9+/=]{40,})` (Azure), `https://hooks\.slack\.com/services/[A-Za-z0-9/]+`, `(?i)\bbasic\s+([A-Za-z0-9+/=]{12,})`. The PEM pattern moves to `private_key`.

Key=value rule (current regex). A value that is **not quoted** is rejected (treated as code, not a secret) when it is an identifier chain with a dot (`req.headers.auth`), contains `(`, or starts with `$`, `${`, `<`, `%` or `{{`. Quoted values are always reported.

### 5.2 Allow lists
An entry is either a literal or `re:<RE2>`. A regex must match the **whole** candidate (wrapped as `^(?:…)$`). A literal is compared after the entity's normalization: digits only for phone, card, iban (alnum, upper case), ru_*; lower case for email; exact for the rest. A per-entity list applies to that entity; the global `allow` applies to all of them. An allowed candidate is **not dropped**: it gets action `pass` and keeps its priority. That way it still wins overlaps and keeps lower-priority detectors off its span (for example, a private IP keeps `phone` off `192.168.1.10`).

### 5.3 Resolution algorithm (per scanned string)
1. For every enabled rule whose `Prefilter` (if any) passes, collect candidates. The priority comes from `Generic`; the action comes from the rule, or `pass` if the candidate is allow-listed.
2. Add exclusion candidates (action `pass`, priority 50).
3. Sort by priority desc, then length desc, then start asc, then rule order (catalogue order, then custom in file order).
4. Accept each candidate in turn if it does not overlap an accepted span. If a rejected candidate is only partly covered, run its own module again on each uncovered piece (offsets shifted) and put the new candidates back into the queue. Pieces get strictly shorter, so this ends. It prevents leaks such as `192.168.1.10 555-1234` turning into a single phone candidate that loses to the IP.
5. Apply the accepted spans from left to right: `pass` keeps the text; `redact`/`block` write a placeholder. A `block` winner adds its entity to `Session.Blocked`. Only winners count for blocking and findings.

### 5.4 False-positive controls for generic tokens
A generic match is reported only if all of the following hold:
- Shannon entropy ≥ `min_entropy` bits/char;
- it does not match `^([A-Z][a-z0-9]+)+$` or `^[a-z]+([A-Z][a-z0-9]+)+$` (CamelCase identifiers);
- no exclusion covers it (it loses to exclusions on priority).
Known formats are not subject to these checks.

### 5.5 Placeholders
- Format: `placeholder`, with `{LABEL}` set to the rule label and `{N}` set to a counter per label, starting at 1. Within one request, equal `(entity, value)` pairs get equal placeholders (current behaviour). Numbering is **per request**, in first-seen order. Clients resend history that only grows at the end, so earlier numbers stay stable from turn to turn. No cross-request vault is kept, so upstream cannot link values across conversations.
- Collision guard: before redacting, find placeholder-shaped text in the non-opaque strings of the request (a regex built from the format, e.g. `\[[A-Z][A-Z0-9_]*_\d+\]`). Those numbers are reserved and the counter skips them, so text a user typed literally is never "restored" into something else.

## 6. Request pipeline

1. Assign a request id (8 random hex). Requests to `GET /_ailter/health` get `200 {"status":"ok"}` and are never forwarded.
2. No body → forward unchanged.
3. Reject with no forwarding: `Content-Encoding` other than identity (415); body larger than `max_body_mb` (413); invalid UTF-8 (415); `multipart/*` (415).
4. If `Content-Type` contains `json` and `json.Valid`, use the JSON walker (6.1). Otherwise scan the whole body as one string.
5. Check the deadline (`scan_timeout_ms`) before each string. When it is exceeded, return 503 (fail-closed).
6. Result: if `Blocked` is non-empty, return 403 (section 8) in enforce mode. In `dry_run`, forward the **original** body. Otherwise forward the redacted body with `Content-Length` fixed.
7. Log a line and an audit record (section 9). Attach the `Restorer` to the request context if `restore` is on and any placeholder was made.

### 6.1 JSON walker
- Replaces `mapStrings`' single `lastKey` with a **key stack**: push on `{`/`[`, pop on `}`/`]`. Array elements inherit the array's key. This fixes `{"tags":[{"k":"1"},"x"]}`, where `"x"` currently gets key `k`.
- Builds a JSON path for logs: `messages[3].content[0].text`; `>` marks a step into embedded JSON (`…function.arguments>password`).
- Keeps the current byte-for-byte guarantee: only changed string literals are re-encoded (`SetEscapeHTML(false)`).
- Object keys are scanned and redacted like values, but rules always match on the **original** key.

### 6.2 Rules applied to each string value, in order
0. **Tool definitions**: the values of the top-level keys `tools` (Anthropic, OpenAI Chat and Responses, Gemini), `functions` (OpenAI legacy), `function_declarations` and `functionDeclarations` (Gemini) are skipped as a whole: not scanned, not rewritten, not counted. Schemas are code: redacting the date in `"$schema": ".../draft/2020-12/schema"` or a number in a description made the provider answer 400 "JSON schema is invalid". The table is `filter.ToolDefKeys()`. It applies to the request top level only. Messages, `system`, prompts, `tool_use` inputs and tool results (user data) are scanned as before.
1. **Skip key**: the nearest key is in `json.skip_keys`. Default: `model`, `role`, `type`, `id`, `tool_use_id`, `tool_call_id`, `media_type`, `stop_reason`, `signature`, `thinking`. IDs must match between `tool_use` and `tool_result`. `thinking` and `signature` are **opaque**: redacting a signed thinking block makes upstream reject it, and its text was produced from already-redacted input. `skip_keys` name protocol fields, so they apply only at the top level structure of the request, not in JSON embedded in strings (depth > 0); opaque keys apply at any depth.
2. **Secret key** (checked before the binary skip): the key matches by the suffix rule (lower-cased with `_`/`-` removed, ends with a secret name) or by the word-split rule (the key split at `_`, `-`, `.`, spaces and camelCase holds the secret name as whole words, followed only by qualifiers such as `key`, `value`, `data`, `access`, `pem`, `base64`; so `aws_secret_access_key` matches and `token_count` does not). Default names: `password`, `passwd`, `pwd`, `secret`, `apikey`, `accesstoken`, `refreshtoken`, `privatekey`, `accesskey`, `signingkey`, `authorization`, `token`, `credentials`. The whole value (length ≥ `key_min_len`, not already a placeholder) becomes a `token` candidate with prio 90, even when it looks like base64. The string is still scanned for other entities, but those lose the overlap.
3. **Binary**: skip a string that starts with `data:<mime>;base64,` (rest of the string), or one of ≥ `skip_base64_min` bytes made only of `[A-Za-z0-9+/=\r\n]` (images, documents, `redacted_thinking.data`). Exception: if the first bytes of such a blob decode to a `-----BEGIN` PEM header, the whole blob is redacted (for example as `[PRIVATE_KEY_n]`).
4. **Embedded JSON**: the trimmed value starts with `{` or `[`, is valid JSON, and depth < `json.embedded_depth` → walk it recursively and re-encode it as a string (covers OpenAI `function.arguments` and JSON tool output).
5. Otherwise, run the scan (5.3).

Numbers: plain JSON integers of 10 or more digits (no fraction, exponent or sign) are scanned too (INN, phone, card). When one is redacted it becomes a JSON string; the restored response keeps the string.

## 7. Response restore

Keep the current `Restorer` (JSON, SSE, placeholders split across deltas, double escaping for `partial_json`/`arguments`). Changes:
- Do not restore under opaque keys (`thinking`, `signature`). The thinking block must go back to upstream with the same bytes it was signed with. The user sees placeholders in the thinking display; this is accepted.
- Restore object keys as well as values.
- Responses API streams (events of type `response.*`, text in the string field `delta`, including `function_call_arguments` with JSON escaping) are carried across events like Anthropic and Chat deltas; the carry is flushed at the matching `*.done`, `response.completed`, `response.failed` or `response.incomplete` event.
- Placeholders not in the mapping, or changed by the model (`[phone_1]`, `PHONE_1`), stay as they are.
- `heldSuffix` uses the first byte of the placeholder format and the longest placeholder actually issued, instead of the hard-coded `[` and 24.
- If a JSON body is larger than `max_body_mb`, a body has `Content-Encoding`, or the content type is unknown, pass it through unrestored and log `warn`. Never truncate.
- Restore errors never fail the response before headers are sent. A stream error closes the client connection.

## 8. Fail-closed behaviour and errors

Request side is always fail-closed, with **no `fail_open` option**: the tool exists only to stop leaks, and `dry_run` covers diagnostics.
- Startup: an invalid config, unknown module/param/field, bad regex, duplicate label or non-loopback listen without `allow_remote` → exit 2.
- Per request: a read error, size or encoding violation, timeout, or a panic in any module (recovered in the handler) → error response, and the original body is never forwarded.
- Response side is fail-open: an unrestored placeholder is safe.

Error body (both Anthropic and OpenAI clients read `error.message`), with header `X-Ailter: blocked|error`:
```json
{"type":"error","error":{"type":"ailter_blocked","message":"AIlter: request blocked: token at messages[3].content[0].text","entities":["token"]}}
```
Status codes: 400 the request body cannot be read (`cannot read the request body`), 403 blocked, 413 too large, 415 encoding/binary/multipart, 503 scan timeout, 500 internal (`type` is `ailter_error`). Messages contain entity names and JSON paths, **never values**.

## 9. Logging, audit, dry-run

- No log line or audit record, at any level, contains a matched value, a part of one, or the surrounding text, with one opt-in exception: the replacements file (below). `debug` adds per-finding `entity`, `path`, `len`.
- Replacements file, `audit.replacements` (off by default, restart-only): the exception to the rule above. It holds the original values, real secrets and personal data in clear text, so it is for tuning filters only; keep it private (mode 0600) and delete it after. It is `audit.replacements.jsonl` in the `audit.path` directory next to `audit.jsonl`, has the rotation of the audit file (`audit.max_mb`) and needs `audit.path` (otherwise a config error, exit 2). One line per replacement: `<HMAC>:<module>:<placeholder>:<value>`. `HMAC` is the 8-hex HMAC-SHA256 of the value with the random per-process key, equal to `fp` of the audit items (written when `audit.fingerprint` or `audit.replacements` is on). `module` is the entity name. `placeholder` is the exact text put into the request (`[PHONE_1]`; the numbering restarts with every request; a custom placeholder format may contain `:`, so the line can be ambiguous and the value is the last field). `value` is the original value on one line (`\\`, `\n`, `\r` escaped), cut at 4096 bytes with `...`. A (module, placeholder, value) triple is written once per process. It is written in `dry_run` (what would be replaced) and for `block` actions. With several configs on one `audit.path`, if the first has neither `fingerprint` nor `replacements`, a later config with `replacements` gets its own key, so its `fp` codes do not match the audit file (a warning is logged). The old key `log.replacements` is an unknown field.
- Info line per request with findings: `req`, `method`, `path`, `outcome` (`forwarded|blocked|dry_run|error`), `findings` (entity → count for this request; the history that agents resend is counted again in every request), `blocked`, `scan_ms`, `bytes`.
- Startup line: listen, upstream, mode, and enabled entities as `name=action/prio`. `dry_run` logs a `warn` at startup: "requests are forwarded UNFILTERED".
- Audit JSONL (one line per request that has findings or an error):
```json
{"ts":"2026-12-11T10:00:00Z","req":"a1b2c3d4","method":"POST","path":"/api/anthropic/v1/messages","mode":"enforce","outcome":"forwarded","bytes":182344,"scan_ms":7,"findings":{"phone":2,"email":1},"blocked":[],"items":[{"entity":"phone","ph":"[PHONE_3]","path":"messages[4].content[0].text","len":16,"fp":"9f2c1a0b"}]}
```
`items` only with `audit.detail`. `ph` is the exact placeholder put into the request (its numbering restarts with every request, so it does not link requests). `fp` only with `audit.fingerprint` or `audit.replacements`: it is the same 8-hex HMAC as the first field of a replacements file line, from one function per process, stable across reloads. The fingerprint links repeats of a value within one process run and nothing more; with `audit.replacements` the value is found by `grep <fp>` in the replacements file.
- `dry_run`: full detection and resolution, block decisions are logged as `would_block`, and the original body is forwarded with no restorer.

## 10. False-positive mitigation summary
Checksums (Luhn, mod-97, INN, SNILS); context words for RU IDs; entropy and identifier-shape checks plus a low priority for generic tokens; the code-expression rejection for key=value; exclusions (`uuid`, `hex_hash` on by default; `iso_date`, `semver` opt-in); allow lists that also protect their spans; skip keys and binary skip; the `scan` subcommand to test configs against real text; `dry_run` with an audit log to measure rates before enforcing. Accepted on purpose: the broad phone rule (long numbers and digit runs with separators; the dot is not a separator, so `1.22.333` versions never match, and `2026-12-15` style dates match only with `min_digits` below 9) because redaction is reversible in responses.

## 11. Performance and limits
- Prefilters: digit entities need ≥ `min_digits` ASCII digits in the string (a single counting pass); `email` needs `@`; `private_key` needs `-----BEGIN`; `url_creds` needs `://`; `iban` needs an upper-case letter followed by a digit.
- Scan cache: an LRU keyed by SHA-256 of the string. The value is the resolved spans (`start`, `end`, rule index, action), never text. It is sized by `cache_mb` (about 64 B per entry + 24 B per span) and rebuilt at startup (the config is immutable). Agents resend the whole history every turn, so most strings hit the cache. Opaque keys and placeholder reservation do not depend on the cache.
- Limits: request body `max_body_mb`; embedded JSON depth `json.embedded_depth`; `scan_timeout_ms` per request; memory ≤ 3 × body + cache.
- Targets, measured by benchmarks (not CI gates): cold scan of 1 MiB of mixed code/text ≤ 150 ms; a 2 MiB agent request with 90 % of strings cached ≤ 15 ms added p95; SSE restore ≤ 1 ms per event and holds back no more than the longest placeholder. Benchmarks: `BenchmarkScanText1MiB`, `BenchmarkRedactJSONAgent` (fixture `internal/filter/testdata/agent_request.json`), `BenchmarkStreamRestore`.

## 12. CLI
```
ailter [serve] [-config f] [-listen addr] [-status-listen addr|off] [-upstream url] [-mode enforce|dry_run] [-log-level l] [-name n] [-check] [-explain]
ailter scan [-config f] [-name n] [-json] [-show] [file]   # no file or "-": stdin; redacted text to stdout, findings table to stderr
ailter check-config [-config f] [-name n]                  # validate; print the effective config with defaults
ailter init [-config f] [-log f] [-status-port N] [-replace-config]   # create the starter config if the file is missing; -replace-config first renames an existing one to <stem>.YYYYMMDD-HHMMSS<ext> (config.jsonc -> config.20260101-120000.jsonc)
ailter install [-config f] [-log f] [-now] [-tray-only] [-status-port N] [-replace-config]    # Windows: run at logon via Task Scheduler (tasks ailter and ailter-tray)
ailter uninstall
ailter status [-config f]                                  # health check of every config
ailter reload [-config f] [-status addr]                   # apply the config file to the running AIlter (section 12.2)
ailter stop [-config f] [-status addr]                     # stop the running AIlter (section 12.3)
ailter version                                             # also -version
ailter help                                                # also -h, --help; exits 0
```
`scan` prints `entity  label  line:col  len  action` per finding. `-show` adds the original value; this is local-only output for tuning. `-json` treats the input as a request body. With no subcommand, the program runs `serve`. `install`, `uninstall` and `status` work on Windows only (exit 1 elsewhere). Exit codes: 0 ok (including `help`), 1 runtime error (for example a port in use), 2 config or flag error (including an unknown command), 3 (`scan` only) something would be blocked.

`-status-listen` also reads `AILTER_STATUS_LISTEN`. On Windows, `install` creates a second Task Scheduler task `ailter-tray` that starts `ailter-tray`; `install -tray-only` creates or refreshes only that task. A missing config is created as the starter config (`config.StarterJSON`, also written by `init` and `install.sh`): `_default` with a commented `log` example (`// "log": {"path": ...}`, path = `-log`, else `ailter.log` in the default log directory; the `-log` directory also serves the commented `audit` example) and, with `-status-port N`, `"status_listen":"127.0.0.1:N"`, plus one named config per provider of `internal/config/starter_providers.json` (embedded; openai, anthropic, gemini, deepseek, zai, qwen, moonshot, kimi-code, mistral, xai, minimax, qwen-coding) listening on 127.0.0.1 from port 8787 upwards, skipping the status port; this also happens with `-tray-only`. An existing config is never edited and the status line to add is printed. The `ailter` task runs `serve -hide-console` (hidden switch) so no console window stays open; `uninstall` removes both tasks.

### 12.1 Status port and tray

One status listener per `serve` process (all configs share it), present only when `status_listen` is set. `GET /_ailter/health` returns `{"status":"ok"}`. `GET /_ailter/status` returns JSON:
`{"version","pid","host","started","uptime_s","shutdown_allowed","config_loaded_at","last_error","configs":[{"name","listen","upstream","mode","requests","redacted","blocked","errors","last_request"}]}`. The `upstream` userinfo is masked. `host` is `os.Hostname()` read once at start (empty when it fails); the tray header reads "AIlter <version> on <host>: running ..." and the tooltip "AIlter on <host>: ..." when it is set, and `ailter status` prints `host: <name>`. `status_listen` stays loopback-only, so watching an AIlter on another machine needs a tunnel or port forward (`ssh -L`, WSL localhost forwarding) and `-status` in the tray. `shutdown_allowed` is the `status_shutdown` setting. `config_loaded_at` (RFC3339, UTC) is when the config was last loaded successfully: the start time, then every successful reload. `last_error` is the error text of the last refused reload (the 400 case of 12.2) and is omitted when the last load worked; a refused reload keeps `config_loaded_at`, a successful one clears `last_error`. The tray shows a disabled menu line "Config loaded HH:MM:SS" (local time, with the date when it is not today) and, only when `last_error` is set, "Last error: <text>" (one line, up to 100 characters; the tooltip has the longer text). `ailter status` prints the same two lines when the status port answers. Unknown path: 404; other method: 405 with `Allow: GET` (the POST paths of 12.2 and 12.3 answer 405 with `Allow: POST` to other methods). The per-proxy `/_ailter/health` stays.

Counters are per config, atomic, kept in memory and reset on restart; they never hold request content. `requests`: requests with a body that went through scanning (including rejected ones); `redacted`: values replaced in forwarded requests (not counted in `dry_run`); `blocked`: requests rejected with 403 by a `block` action; `errors`: requests rejected by scanning (415, 413, 500, 503) or failed towards the upstream (502; a client that went away is not counted); `last_request`: time of the last scanned request, empty when none.

`ailter-tray` is a separate program. It takes the address from `-status`, `AILTER_STATUS_ADDR`, the config's `status_listen`, and `http://127.0.0.1:8786` only when no config is known. When the config exists and `status_listen` is off it does not poll: header "AIlter: status port is off (set status_listen in the config)", grey icon, "Open config" works. Otherwise it polls the status port, shows a menu and tooltip with the counters, and switches the icon: green (running), grey (stopped, no answer), amber (running with at least one config in `dry_run`). While the proxy answers the menu has "Stop AIlter" when its status body says `shutdown_allowed` (POST of section 12.3; the note is "stop requested", "stop is disabled in the config (status_shutdown)" on 403, or "stop failed: <error>"; no confirmation), and "Reload config" (POST of section 12.2; the result, for example "reloaded", "reloaded, restart needed: zai: listen" or "reload failed: <error>", is appended to the header and the tooltip for 15 seconds). While it does not answer (and the status port is on) the menu has "Launch AIlter": it runs the first working step of `tray.LaunchPlan`, the background service (`systemctl --user start ailter`, `schtasks /Run /TN ailter`, `launchctl kickstart gui/<uid>/<launchd label>`), then `<ailter> serve [-config f]` detached without a console window; a failure is shown as "launch failed: <error>". Without a desktop session (headless) it exits 0. Options: `-status`, `-interval`, `-config`, `-log`, `-ailter`, `-start` (launch AIlter at startup if it does not answer), `-version`, `-debug-log`.

### 12.2 Reload

`POST /_ailter/reload` on the status port, and `ailter reload [-config f] [-status addr]` which sends it (address: `-status`, else `status_listen` of the config found by the usual rules; status port off: exit 2 with a message). The process re-reads the config file it started with (the path is fixed at start), with the same flags and environment, through the same loader as at start (`config.LoadAll`: named configs, `_default`, flag > environment > file). Nothing is applied unless the whole file is valid, and every running config can build its engine and network setup: otherwise the old configs stay and the answer is `400 {"error": "<text of the config error>"}` (the text is the one `serve -check` prints; it names the field and never contains request content).

Applied, for every running config that is still in the file: the engine and the per-request settings, that is `allow`, `exclude`, `modules`, `custom`, `json`, `placeholder`, `cache_mb`, `mode`, `restore`, `max_body_mb`, `scan_timeout_ms`, and the outbound `network.*` (`proxy`, `bind`, `ca_file`, `dial_timeout_ms`: a new transport is built, swapped in atomically and the old one closes its idle connections; requests in flight finish on the old one; a `network` block that cannot be built refuses the whole reload). The proxy keeps them in one immutable value behind an atomic pointer; a request reads it once, so it is filtered wholly by the old or wholly by the new rules, and no lock is taken on the request path. Counters, audit and log files and listeners are not touched.

Not applied (reported as "restart needed", compared with what runs, so a second reload reports the same): `listen`, `upstream`, `log.*`, `audit.*` (per config, as key paths), `status_listen` and `status_shutdown` (once each, process-wide, empty `config`), and the set of configs (`config added`, `config removed`; a removed config keeps running). `TestReloadClassification` makes every top-level setting either applied or listed in `config.restartSettings`.

Answer `200`: `{"applied":["zai"],"restart_needed":[{"config":"zai","fields":["listen","log.level"]},{"config":"","fields":["status_listen"]}]}` (both arrays are always present). The request must have `Content-Type: application/json` (otherwise 415) and no `Origin` header (otherwise 403), so a web page cannot trigger it; other methods on the path: 405 with `Allow: POST`; without a reload hook (never in `serve`) the path is 404. Reloads are serialized. Exit codes of the command: 0 applied (also with restart-needed entries), 2 refused by the process, invalid local config or status port off, 1 no answer. There is no SIGHUP.

### 12.3 Stop

`POST /_ailter/shutdown` on the status port, and `ailter stop [-config f] [-status addr]` which sends it (address as for `ailter reload`). The request has the same guards as reload: other methods 405 with `Allow: POST`, no `Origin` header (403), `Content-Type: application/json` (415). With `status_shutdown` false the answer is `403 {"error": ...}` and nothing stops; the hook is never called. Otherwise the answer is `202 {"status":"stopping"}`, written and flushed first; then the serve context is cancelled, the same path as SIGINT/SIGTERM: the status listener is shut down gracefully (the 202 reaches the caller), then every proxy listener, and the process exits 0. Without a shutdown hook (never in `serve`) the path is 404. Exit codes of the command: 0 accepted, 2 refused (403) or invalid local config or status port off, 1 no answer. There is no flag or environment variable for `status_shutdown`.

Service managers treat exit code 0 as a deliberate stop: Task Scheduler (`RestartOnFailure`), systemd (`Restart=on-failure`) and the launchd agent written by `install.sh` (`KeepAlive` with `SuccessfulExit` false) do not restart it; a crash (non-zero exit) is still restarted.

Example run: `AILTER_MODE=dry_run ailter -config ~/.config/ailter/config.jsonc`, then point the agent at `http://127.0.0.1:8787/api/anthropic`.

## 13. Acceptance tests

Config
1. A file with named configs, `{"zai":{"modules":{"token":"block"}}}`, loads; the other entities are off because they are not listed. The flat short form `{"modules":{...}}` is rejected (a top-level key is a config name; `_default` holds shared values). `-check` validates every config; `-explain` shows the origin of each value. Precedence: code < `_default` < config < env < flags.
2. An unknown top-level field, unknown module, unknown param, bad regex, duplicate label, or `listen: 0.0.0.0:8787` without `allow_remote` → exit 2, and the message names the field.
3. Precedence: a flag beats env, which beats the config, which beats `_default`, which beats built-in defaults (table test).
4. `check-config` prints the effective config; unlisted entities show action `off`. An empty `modules` (and no `custom`) prints the warning `no modules enabled, nothing is filtered`.

Detection (in `internal/modules`, table-driven, expected output strings)
5. All current `TestRedact` cases pass unchanged.
6. `-----BEGIN OPENSSH PRIVATE KEY-----\nabc` (no END) → `[PRIVATE_KEY_1]` covers it all.
7. `postgres://admin:s3cr3t@db.internal:5432/x` → `postgres://[CREDS_1]@db.internal:5432/x`.
8. `DE89 3704 0044 0532 0130 00` → `[IBAN_1]`; the same with one digit changed → not IBAN (→ phone).
9. `ИНН 7707083893` → `ИНН [INN_1]`; `7707083893` alone → `[PHONE_1]`.
10. `server 8.8.8.8` → `server [IP_1]`; `127.0.0.1:8080` and `192.168.1.10` unchanged; `2001:db8::1` unchanged (documentation range); `std::vector` unchanged.
11. `AIzaSyA-1234567890abcdefghijklmnopqrstu` → `[TOKEN_1]`; a Telegram bot token → `[TOKEN_1]`.
12. `const token = req.headers.authorization` unchanged; `token = "abc123xyz789"` → value redacted.
13. `AbstractSingletonProxyFactoryBeanImpl` unchanged; `AAAAAAAAAAAAAAAAAAAAAAAA` unchanged (entropy).
14. A git SHA (40 hex) and a UUID unchanged by default; a UUID with `exclude: []` and `phone` listed → its 12-digit tail is `[PHONE_1]`.
15. Custom literal `Acme Corp` matches `acme corp` and does not match `AcmeCorporation`.

Resolution and placeholders
16. `192.168.1.10 555-1234` → `192.168.1.10 [PHONE_1]` (remainder re-scan).
17. `card 4111 1111 1111 1111` → `[CARD_1]`, not `[PHONE_1]` (priority).
18. Allow `re:^\+7 ?800.*` keeps `+7 800 555-35-35`; a different phone in the same string is still redacted.
19. Input that already contains `[PHONE_1]` plus a new phone → the new one becomes `[PHONE_2]`; the response restores only `[PHONE_2]`.
20. Custom format `<<{LABEL}-{N}>>` works end-to-end, including SSE split restore.

JSON
21. `{"tags":[{"k":"1"},"x@y.com"]}`: the path of the finding is `tags[1]`.
22. `{"type":"thinking","thinking":"call +7 916 123-45-67","signature":"…"}` is forwarded byte-identical.
23. A base64 image `source.data` (300 KB) is forwarded byte-identical; a `data:image/png;base64,…` URL likewise.
24. `{"db_password":"x1"}` unchanged (`key_min_len`); `{"dbPassword":"hunter22"}` → `[TOKEN_1]`.
25. OpenAI `"arguments":"{\"password\":\"hunter22\",\"to\":\"a@b.com\"}"` → both are redacted inside, and the outer JSON stays valid.
26. `tool_use.id` and `tool_result.tool_use_id` are unchanged.

Proxy
27. A block returns 403 with the error shape from section 8, the path appears in the message, upstream receives nothing, and no value appears in the body or logs (assert with a log capture).
28. A module that panics → 500, upstream receives nothing.
29. A scan timeout (`scan_timeout_ms: 1` with a slow fake module) → 503, upstream receives nothing.
30. gzip request → 415; 65 MiB → 413; invalid UTF-8 → 415; multipart → 415.
31. `dry_run`: upstream receives the original body; the log has `outcome=dry_run` and `would_block`.
32. `/_ailter/health` → 200 and is not forwarded.
32a. `GET /_ailter/status` on the status port → 200 JSON with `version`, `pid`, `started`, `uptime_s` and one entry per config with the fields of 12.1; upstream userinfo is masked; unknown path → 404; `POST` → 405 with `Allow: GET`.
32b. `status_listen` validation: a non-loopback host, a missing port, or a value equal to some `listen` → exit 2 naming the field; `off` disables the listener; two configs with different `status_listen` → exit 2.
32c. A status port held by another program logs a warning and the proxy still starts and serves requests.
32d. Counters: a redacted request raises `requests` and `redacted`; a blocked one raises `blocked`; a 415 or an upstream failure raises `errors`; `dry_run` does not raise `redacted`; counters start at 0 after a restart.
32e. No `status_listen`: no status port (`-explain` shows `status_listen = off`). A second `serve` whose status address already answers `/_ailter/health` → exit 1, message "another AIlter is already running".
32f. `POST /_ailter/reload` after the config file changed an `allow` entry: the next request uses it, counters keep counting; an invalid file → 400 with the error, the old rules stay; a changed `listen`, `upstream`, `log`, `audit`, `status_listen`, an added or removed config → listed in `restart_needed`, the running listeners unchanged; no `Content-Type: application/json` → 415; an `Origin` header → 403; `GET` → 405 with `Allow: POST`. `ailter reload` exits 0 / 2 / 1 as in 12.2. Swapping the engine under concurrent requests is race-free (`go test -race`).
32g. `POST /_ailter/shutdown` (JSON, no `Origin`) → 202, then `serve` exits 0 and both listeners are closed; with `status_shutdown: false` → 403, the process keeps running and `GET /_ailter/status` shows `shutdown_allowed: false`; no `Content-Type: application/json` → 415; an `Origin` header → 403; `GET` → 405 with `Allow: POST`. `ailter stop` exits 0 / 2 / 1 as in 12.3; two configs with different `status_shutdown` → exit 2.

Restore
33. Existing restore tests pass. A placeholder split over 3 SSE deltas is restored. A `thinking_delta` placeholder is **not** restored.
34. A JSON response larger than the limit is passed through complete and unrestored (no truncation).

Audit
35. An audit file is created with mode 0600. With `detail` and `fingerprint`, the same value in two requests gives the same `fp`; after a restart, `fp` differs. A grep for the original values in the file finds nothing.

## 14. Implementation order (historical, all steps done)
Each step builds and passes `go test ./...` before the next one starts.
1. `internal/config`: schema, defaults, string/object module union (`UnmarshalJSON`), strict decoding, env/flags, validation, `check-config`. `main.go` uses it.
2. `filter` engine: `Match.Generic`, `Rule`, `pass` action, priority resolution with remainder re-scan, allow lists, exclusions, placeholder format and reservation. Port the existing tests.
3. JSON walker: key stack, paths, skip/opaque keys, binary skip, secret keys, embedded JSON. Restorer: opaque keys, key restore, generic `heldSuffix`, no truncation.
4. Entities: `private_key` split, extended token list, key=value code rejection, generic entropy/shape checks, `url_creds`, `iban`, `ip`, `ru_*`, prefilters. Steps 4 and 5 touch different files and can run in parallel after step 2.
5. Custom entities (literals and patterns).
6. Proxy: fail-closed wrapper (recover, timeout), error shape, multipart rejection, health, request id, `dry_run`, `internal/audit`.
7. Scan cache plus benchmarks and the agent-request fixture.
8. `scan` subcommand; README update (config reference links to this spec).

## 15. Decisions to confirm (historical, all resolved as listed)
Each item is local to its section; changing one only changes that section and its tests.
1. Unlisted modules are off: an entity is active only when listed (4.2). Earlier versions switched them on.
2. `thinking`/`signature` are opaque: not redacted, not restored (6.2, 7).
3. Placeholders are numbered per request, with no cross-request vault (5.5).
4. RU IDs need context words; without them the numbers fall back to `phone` (5.1).
5. Headers, URL and query are not scanned (1).
6. There is no fail-open option (8).
7. `uuid` and `hex_hash` are excluded by default; 32-hex strings are not excluded (they may be API keys) (5.1).
8. `min_entropy` 3.0 and `skip_base64_min` 256 need tuning against a real traffic corpus (5.4, 6.2).
9. `ip`, when listed, handles public addresses only (5.1).
10. The error body shape changes (8).
