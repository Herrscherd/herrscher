package manager

import (
	"context"
	"encoding/json"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestSessionListCarriesTheBriefOfASubagentApartFromItsTask(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.Sessions = []state.Session{{Name: "inventaire-tui", Agent: "agent", Parent: "lead"}}
	p := transcripts.Path(h.PartDir(), "inventaire-tui")
	for _, e := range []transcripts.Entry{
		{Ts: "2026-07-26T14:03:00Z", Role: "user", Text: "liste les messages du client"},
		{Ts: "2026-07-26T14:03:04Z", Role: "assistant", Text: "je lis le client", DurMs: 4000},
		{Ts: "2026-07-26T14:05:00Z", Role: "user", Text: "regarde aussi le web"},
	} {
		if err := transcripts.Append(quietLog(), p, e); err != nil {
			t.Fatal(err)
		}
	}
	out, err := plainJSON(h.sessionListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatal(err)
	}
	var rows []protocol.SessionRow
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("not JSON: %v (%q)", err, out)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %+v, want one", rows)
	}
	if rows[0].Brief != "liste les messages du client" {
		t.Fatalf("brief = %q, want the departure instruction", rows[0].Brief)
	}
	if rows[0].Task != "regarde aussi le web" {
		t.Fatalf("task = %q, want the last user text", rows[0].Task)
	}
}

func TestSessionListOmitsTheBriefOfASessionWithoutTranscript(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.Sessions = []state.Session{{Name: "alpha", Agent: "roblox"}}
	out, err := plainJSON(h.sessionListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("not JSON: %v (%q)", err, out)
	}
	if _, present := rows[0]["brief"]; present {
		t.Fatalf("brief key present without transcript: %v", rows[0])
	}
}
