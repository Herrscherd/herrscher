package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func forgetAs(st *state.State, principal authz.Principal) error {
	ctx := context.WithValue(context.Background(), corePrincipalKey{}, principal)
	verb := mustCmd(memoryForgetVerb(newHostMessages(), clitext.NewMessages(), languageSource(func() i18n.Language { return i18n.English }), st))
	_, err := verb.Run(ctx, contracts.Input{Args: map[string]string{"key": "k"}})
	return err
}

func unlinkAs(st *state.State, principal authz.Principal) error {
	ctx := context.WithValue(context.Background(), corePrincipalKey{}, principal)
	verb := mustCmd(memoryUnlinkVerb(newHostMessages(), clitext.NewMessages(), languageSource(func() i18n.Language { return i18n.English }), st))
	_, err := verb.Run(ctx, contracts.Input{Args: map[string]string{"from": "a", "to": "b"}})
	return err
}

func TestAReadOnlyMemberCannotForgetInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	if err := forgetAs(st, authz.Principal{ID: "chat:2", Session: "lead"}); !errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("a lire member forgot in a governed project: err = %v, want errProjectRoleTooLow", err)
	}
}

func TestAReadOnlyMemberCannotUnlinkInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	if err := unlinkAs(st, authz.Principal{ID: "chat:2", Session: "lead"}); !errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("a lire member unlinked in a governed project: err = %v, want errProjectRoleTooLow", err)
	}
}

func TestAWriterPassesTheRoleCheckToForgetAndUnlink(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.SetProjectMemberRole("shop", "lea", state.ProjectRoleWrite, state.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	principal := authz.Principal{ID: "chat:2", Session: "lead"}
	if err := forgetAs(st, principal); errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("an write member was refused forget: %v", err)
	}
	if err := unlinkAs(st, principal); errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("an write member was refused unlink: %v", err)
	}
}

func TestAReadOnlyMemberForgetsInAnOpenMemoryProjectEvenInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.AddProject(state.Project{Name: "open", Repos: []string{"open"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "learns", Project: "shop", Person: "lea", MemoryProject: "open"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := forgetAs(st, authz.Principal{ID: "chat:2", Session: "learns"}); errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("a session whose memory is open was refused forget: %v", err)
	}
}
