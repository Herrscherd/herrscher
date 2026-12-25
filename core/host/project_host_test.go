package host

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestTheMountedProjectVerbsAreDecidedByTheRunningDaemon(t *testing.T) {
	reg := realRegistry(t)
	var sent []string
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(_ context.Context, _ string, argv []string) (string, bool, error) {
		sent = argv
		return "[]", true, nil
	}, false)
	out, err := dispatchText(context.Background(), reg, []string{"project", "list", "--json"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if out != "[]" {
		t.Fatalf("out = %q, want the daemon to decide", out)
	}
	if got := strings.Join(sent, " "); got != "project list --json" {
		t.Fatalf("argv = %q, want the invocation rebuilt as typed", got)
	}
}

func TestHubCreateForwardsTheRepo(t *testing.T) {
	spec := contracts.CreateSession{Name: "demo", Project: "shop", Repo: "api"}
	if got := createArgs(spec, "", "")["repo"]; got != "api" {
		t.Fatalf("repo arg = %q, want api", got)
	}
	if _, ok := createArgs(contracts.CreateSession{Name: "demo", Project: "shop"}, "", "")["repo"]; ok {
		t.Fatal("an unset repo must not be sent")
	}
}

func TestSessionInfosCarryTheRepo(t *testing.T) {
	st := state.NewState(t.TempDir() + "/s.json")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "demo", Project: "shop", Repo: "api"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "bare", Project: "solo"}, nil); err != nil {
		t.Fatal(err)
	}
	got := make(map[string]string)
	for _, info := range sessionInfos(t.Context(), st, t.TempDir(), transcripts.NewCache(discardLogger()), nil, compactPolicy(t, 0), knownTermsOfSessions(nil)) {
		got[info.Name] = info.Repo
	}
	if got["demo"] != "api" {
		t.Fatalf("repo of demo = %q, want api", got["demo"])
	}
	if got["bare"] != "" {
		t.Fatalf("a session without a repo reports no repo, got %q", got["bare"])
	}
}
