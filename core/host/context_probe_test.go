package host

import (
	"encoding/json"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestEncodeContextSizesIsTheJSONOfTheParts(t *testing.T) {
	parts := []contracts.InjectedPart{{Part: contracts.ContextMemory, Tokens: 1200, Items: new(2), Keys: []string{"m1", "m2"}}}
	raw, err := encodeContextSizes(parts)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	var back []contracts.InjectedPart
	if err := json.Unmarshal([]byte(raw), &back); err != nil || !sameJSON(t, back, parts) {
		t.Fatalf("encoded %q decodes to %+v (%v), want %+v", raw, back, err, parts)
	}
}
