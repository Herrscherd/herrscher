package host

import (
	"encoding/json"
	"io"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestSessionOverviewJSONCarriesTheTitleOnlyWhenSet(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, sess := range []state.Session{
		{Name: "alpha", Title: "Refacto auth"},
		{Name: "beta"},
	} {
		if err := st.AddSessionInSlot(sess, nil); err != nil {
			t.Fatal(err)
		}
	}
	overview := mustCmd(sessionOverviewVerb(overviewSource{
		st:        st,
		branches:  &fakeWTC{},
		partDir:   t.TempDir(),
		sessions:  newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil),
		approvals: newApprovalTableWithNoMountedLeaf(io.Discard),
		folds:     transcripts.NewCache(discardLogger()),
		seen:      newSeenTable(time.Now()),
	}))
	res, err := overview.Run(t.Context(), contracts.Input{})
	if err != nil {
		t.Fatalf("session overview: %v", err)
	}
	raw, ok := res.Data().(string)
	if !ok {
		t.Fatalf("session overview data = %T, want the JSON text", res.Data())
	}
	var rows []map[string]json.RawMessage
	if err = json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatalf("session overview JSON: %v", err)
	}
	byName := make(map[string]map[string]json.RawMessage, len(rows))
	for _, row := range rows {
		byName[string(row["name"])] = row
	}
	if got := string(byName[`"alpha"`]["title"]); got != `"Refacto auth"` {
		t.Fatalf("overview title of alpha = %s, want %q", got, "Refacto auth")
	}
	if _, has := byName[`"beta"`]["title"]; has {
		t.Fatal("overview of a session without a title carries a title key, want it absent")
	}
}
