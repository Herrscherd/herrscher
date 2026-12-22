package manager

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionHistoryJSONCarriesTheInjectedSizesOfATurn(t *testing.T) {
	dir := t.TempDir()
	injected := []contracts.InjectedPart{{Part: contracts.ContextMemory, Tokens: 900, Items: new(1), Keys: []string{"m1"}}, {Part: contracts.ContextSkills, Tokens: 120}}
	seedTranscript(t, dir, []state.TranscriptEntry{
		{Ts: "t1", Role: "user", Text: "look", TurnID: "turn_t"},
		{Ts: "t2", Role: "assistant", Text: "found", TurnID: "turn_t", Injected: injected},
	})
	turns := historyJSON(t, &Handler{partDir: dir}, map[string]string{"name": "alpha"})
	if len(turns) != 1 || !slices.EqualFunc(turns[0].Injected, injected, sameSizes) {
		t.Fatalf("turns = %+v, want one turn carrying %+v", turns, injected)
	}
}

func sameSizes(got, want contracts.InjectedPart) bool {
	return got.Part == want.Part && got.Tokens == want.Tokens && sameCount(got.Items, want.Items) && slices.Equal(got.Keys, want.Keys)
}

func sameCount(got, want *int) bool {
	if got == nil || want == nil {
		return got == want
	}
	return *got == *want
}
