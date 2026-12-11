# ai-filter

Local filtering proxy for ZCode (and any Anthropic/OpenAI-compatible client). It redacts personal data and secrets from request bodies before they leave the machine and restores the originals in responses.

```
client ──► ai-filter (127.0.0.1:8787) ──► upstream API
```

## Run

```bash
go run ./cmd/ai-filter -upstream https://api.z.ai
```

Point the client at `http://127.0.0.1:8787/api/anthropic` instead of `https://api.z.ai/api/anthropic` (the path is kept, only the host is replaced).

## Config (`-config file.json`)

```json
{
  "listen": "127.0.0.1:8787",
  "upstream": "https://api.z.ai",
  "restore": true,
  "modules": {"phone": "redact", "email": "redact", "token": "block", "card": "redact"}
}
```

Phone matches any run of 6+ digits with optional separators (aggressive: dates and long numbers match too). Token adds generic templates for long unbroken runs of capitals, mixed-case letters, and letters with digits (thresholds in `internal/modules/token.go`).

Actions: `redact`, `block` (reject with 403), `off`. Without `modules` all are on with `redact`.

## Adding a module

Implement `filter.Module` (`Name`, `Find`) in `internal/modules/` and register it in `modules.go`.

## Limits

Headers, URL and query are not filtered. Compressed or binary request bodies are rejected.
