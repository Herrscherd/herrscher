package manager

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestSessionHistoryJSONCarriesTheInjectedSizesOfATurn(t *testing.T) {
	dir := t.TempDir()
	injected := []contracts.InjectedPart{{Part: contracts.ContextMemory, Tokens: 900, Items: new(1), Keys: []string{"m1"}}, {Part: contracts.ContextSkills, Tokens: 120}}
	seedTranscript(t, dir, []transcripts.Entry{
		{Ts: "t1", Role: "user", Text: "look", TurnID: "turn_t"},
		{Ts: "t2", Role: "assistant", Text: "found", TurnID: "turn_t", Injected: injected},
	})
	turns := historyJSON(t, &Handler{messages: clitext.NewMessages(), partDir: dir}, map[string]string{"name": "alpha"})
	if len(turns) != 1 || !sameJSON(t, turns[0].Injected, injected) {
		t.Fatalf("turns = %+v, want one turn carrying %+v", turns, injected)
	}
}
