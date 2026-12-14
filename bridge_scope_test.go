package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAnUnreadableStateFailsClosedOnGovernance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !projectGoverned(path, "neublox", slog.Default()) {
		t.Fatal("an unreadable state read as an ungoverned project, so the learner kept the guessed scope")
	}
}

func TestResolverPicksAKnownProjectAndEnsuresItsRoot(t *testing.T) {
	m := &recordingMem{known: []contracts.Node{
		{Key: "projects/herrscher", Kind: contracts.KindProject},
		{Key: "projects/neublox", Kind: contracts.KindProject},
	}}
	r := vaultScopeResolver{mem: m, log: slog.Default()}

	if got := r.Resolve(context.Background(), "je bosse sur neublox"); got != "neublox" {
		t.Fatalf("Resolve = %q, want neublox", got)
	}
	if len(m.projects) != 1 || m.projects[0] != [2]string{"projects/neublox", "neublox"} {
		t.Fatalf("the chosen root was not ensured: %+v", m.projects)
	}
}

func TestResolverIsSilentWhenThePromptNamesNothingKnown(t *testing.T) {
	m := &recordingMem{known: []contracts.Node{{Key: "projects/herrscher", Kind: contracts.KindProject}}}
	r := vaultScopeResolver{mem: m, log: slog.Default()}

	if got := r.Resolve(context.Background(), "on continue"); got != "" {
		t.Fatalf("Resolve = %q, want empty", got)
	}
	if len(m.projects) != 0 {
		t.Fatalf("nothing was chosen, so nothing should have been ensured: %+v", m.projects)
	}
}

func TestResolverSurvivesAnUnreadableVault(t *testing.T) {
	m := &recordingMem{searchErr: errors.New("vault gone")}
	r := vaultScopeResolver{mem: m, log: slog.Default()}

	if got := r.Resolve(context.Background(), "neublox"); got != "" {
		t.Fatalf("Resolve = %q, want empty", got)
	}
}
