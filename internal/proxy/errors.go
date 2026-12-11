package proxy

import "encoding/json"

// marshalErr renders the Anthropic/OpenAI-compatible error body.
func marshalErr(e map[string]any) []byte {
	b, _ := json.Marshal(map[string]any{"type": "error", "error": e})
	return b
}

func jsonValid(b []byte) bool { return json.Valid(b) }
