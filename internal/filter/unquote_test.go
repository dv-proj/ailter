package filter_test

import (
	"encoding/json"
	"math/rand"
	"testing"

	"github.com/dv-proj/ailter/internal/filter"
)

func TestUnquoteMatchesEncodingJSON(t *testing.T) {
	r := rand.New(rand.NewSource(9))
	parts := []string{`a`, `é`, `\"`, `\\`, `\/`, `\n`, `\t`, `\r`, `\b`, `\f`, `A`, `é`, `€`, `😀`, `\ud83d`, `\ude00`, `\u`, `\u12`, `\x`, ` `, `日本`, `😀`}
	for i := 0; i < 20000; i++ {
		var raw []byte
		for k := r.Intn(8); k >= 0; k-- {
			raw = append(raw, parts[r.Intn(len(parts))]...)
		}
		quoted := append(append([]byte{'"'}, raw...), '"')
		var want string
		if err := json.Unmarshal(quoted, &want); err != nil {
			continue // invalid JSON never reaches the walker
		}
		if got, ok := filter.Unquote(raw); ok && got != want {
			t.Fatalf("%q: got %q want %q", raw, got, want)
		}
	}
}
