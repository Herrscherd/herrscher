package host

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func twoPersonState(t *testing.T) *state.State {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, person := range []string{"ana", "bob"} {
		if err := st.AddPerson(organisation.Person{ID: person, Name: person, Identities: []string{person}}); err != nil {
			t.Fatal(err)
		}
	}
	for name, person := range map[string]string{"alpha": "ana", "beta": "bob"} {
		if err := st.AddSessionInSlot(state.Session{Person: person, Name: name, ChannelID: "chan-" + name, Dir: t.TempDir()}, nil); err != nil {
			t.Fatal(err)
		}
		record := forge.PullRequestRecord{Number: 40 + len(name), State: contracts.PullRequestOpen, Merge: contractsforge.MergeStateClean, Checks: contracts.ChecksPassed}
		if err := st.RecordPullRequest(name, record); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

func anaAs(holder authz.Holder) context.Context {
	return authz.WithHolder(withPrincipal(authz.Principal{ID: "ana"}), holder)
}

func inboxSessions(caller context.Context, t *testing.T) []string {
	t.Helper()
	st := twoPersonState(t)
	res, err := deskRegistry(t, st, sessionforgetest.Needs(st, nil), nil).Dispatch(caller, []string{nsSession, "pr", "inbox", "--json"})
	if err != nil {
		t.Fatalf("inbox: %v", err)
	}
	out, err := cli.Render(clitext.NewMessages(), res, nil, true, i18n.English)
	if err != nil {
		t.Fatalf("inbox render: %v", err)
	}
	var rows []struct {
		Session string `json:"session"`
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("inbox %q does not decode: %v", out, err)
	}
	seen := make([]string, 0, len(rows))
	for _, row := range rows {
		seen = append(seen, row.Session)
	}
	return seen
}

func TestPRInboxShowsTheSessionsItsCallerMaySee(t *testing.T) {
	cases := []struct {
		name   string
		caller func() context.Context
		want   []string
	}{
		{name: "a member sees its own", caller: func() context.Context { return anaAs(authz.Human(authz.RoleMember)) }, want: []string{"alpha"}},
		{name: "the owner sees every one", caller: func() context.Context { return anaAs(authz.Human(authz.RoleOwner)) }, want: []string{"alpha", "beta"}},
		{name: "a session sees its lineage", caller: func() context.Context { return withPrincipal(authz.SessionPrincipal("alpha")) }, want: []string{"alpha"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if seen := inboxSessions(tc.caller(), t); !slices.Equal(seen, tc.want) {
				t.Fatalf("inbox = %v, want %v", seen, tc.want)
			}
		})
	}
}
