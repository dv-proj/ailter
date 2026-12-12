package proxy

import "encoding/json"

// envelopeType is the "type" of the outer error object, as the Anthropic and
// OpenAI APIs write it.
const envelopeType = "error"

// jsonKeyType is the key of the error kind in the error objects.
const jsonKeyType = "type"

// marshalErr renders the Anthropic/OpenAI-compatible error body.
func marshalErr(e map[string]any) []byte {
	b, _ := json.Marshal(map[string]any{jsonKeyType: envelopeType, "error": e})
	return b
}

func jsonValid(b []byte) bool { return json.Valid(b) }
