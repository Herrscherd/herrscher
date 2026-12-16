package manager

import (
	"context"
	"encoding/json"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionListJSONCarriesTheTitleOnlyWhenSet(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.Sessions = []state.Session{
		{Name: "alpha", Agent: "roblox", Title: "Refacto auth"},
		{Name: "beta", Agent: "roblox"},
	}
	out, err := cli.Plain(h.sessionListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %v (%q)", err, out)
	}
	if len(got) != 2 || got[0]["title"] != "Refacto auth" {
		t.Fatalf("title of alpha = %v, want \"Refacto auth\"", got)
	}
	if _, present := got[1]["title"]; present {
		t.Fatalf("session without title must omit the field, got: %v", got[1])
	}
}
