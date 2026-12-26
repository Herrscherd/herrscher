package manager

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/launchtest"
)

func declareProjectHost(t *testing.T, st *state.State) {
	t.Helper()
	const host = "build1"
	if err := st.AddHost(fleet.Host{Name: host}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProject(projects.Project{Name: "app", Repos: []string{"app"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProjectHost("app", host, authz.PersonActor(authz.LocalPersonID), time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestASessionWithoutHostLandsOnTheHostOfItsProject(t *testing.T) {
	h, hs, localWT, st := handlerWithHosts(t)
	declareProjectHost(t, st)
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "project", "app")); err != nil {
		t.Fatal(err)
	}
	if len(hs.wt.created) != 1 || len(localWT.created) != 0 {
		t.Fatalf("the session must run on the project's host, remote=%v local=%v", hs.wt.created, localWT.created)
	}
	if sess, _ := st.FindSession("demo"); sess.Host != "build1" {
		t.Fatalf("the session must record the project's host, got %q", sess.Host)
	}
}

func TestTheAccountOfASessionIsCheckedOnTheHostOfItsProject(t *testing.T) {
	h, hs, localWT, st := handlerWithHosts(t)
	declareProjectHost(t, st)
	refusal := errors.New("the host does not have the account")
	world := launchWorld(h)
	world.CheckAccount = func(context.Context, launchtest.Account) error { return refusal }
	asked := args("name", "demo", "project", "app", "vendor", "banyan", "account", "perso")
	if err := h.PreflightAccount(localCtx(), asked); !errors.Is(err, refusal) {
		t.Fatalf("preflight err = %v, want the refusal of the project's host", err)
	}
	if _, err := h.sessionCreateRun(localCtx(), asked); !errors.Is(err, refusal) {
		t.Fatalf("create err = %v, want the refusal of the project's host", err)
	}
	onTheHost := launchtest.Account{Host: "build1", Vendor: "banyan", Name: "perso"}
	if want := []launchtest.Account{onTheHost, onTheHost}; !slices.Equal(world.Accounts, want) {
		t.Fatalf("accounts checked = %v, want %v", world.Accounts, want)
	}
	if len(hs.wt.created) != 0 || len(localWT.created) != 0 {
		t.Fatalf("a refused account must not create a worktree, remote=%v local=%v", hs.wt.created, localWT.created)
	}
	if _, ok := st.FindSession("demo"); ok {
		t.Fatal("a refused account must not record the session")
	}
}

func TestASessionOnAnUndeclaredHostOfItsProjectIsRefusedBeforePlacement(t *testing.T) {
	h, hs, localWT, st := handlerWithHosts(t)
	declareProjectHost(t, st)
	_, err := h.sessionCreateRun(localCtx(), args("name", "demo", "project", "app", "host", "build2"))
	if !errors.Is(err, projects.ErrHostUnknown) {
		t.Fatalf("an undeclared host must be refused with ErrHostUnknown, got %v", err)
	}
	if len(hs.wt.created) != 0 || len(localWT.created) != 0 {
		t.Fatalf("a refused host must not create a worktree, remote=%v local=%v", hs.wt.created, localWT.created)
	}
	if _, ok := st.FindSession("demo"); ok {
		t.Fatal("a refused host must not record the session")
	}
}

func TestASessionOnTheLocalHostOfAProjectThatLivesElsewhereIsRefused(t *testing.T) {
	h, hs, localWT, st := handlerWithHosts(t)
	declareProjectHost(t, st)
	_, err := h.sessionCreateRun(localCtx(), args("name", "demo", "project", "app", "host", "local"))
	if !errors.Is(err, projects.ErrHostUnknown) {
		t.Fatalf("the local host must be refused for a project on build1, got %v", err)
	}
	if len(hs.wt.created) != 0 || len(localWT.created) != 0 {
		t.Fatalf("a refused host must not create a worktree, remote=%v local=%v", hs.wt.created, localWT.created)
	}
}

func TestALocalSessionCannotJoinAProjectThatLivesOnAnotherHost(t *testing.T) {
	h, hs, localWT, st := handlerWithHosts(t)
	declareProjectHost(t, st)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "demo", Repo: "app"}, nil); err != nil {
		t.Fatal(err)
	}
	_, err := h.sessionSetProjectRun(localCtx(), args("name", "demo", "project", "app"))
	if !errors.Is(err, projects.ErrHostUnknown) {
		t.Fatalf("a local session moved into a project on build1: err = %v, want ErrHostUnknown", err)
	}
	if len(hs.wt.created) != 0 || len(localWT.created) != 0 {
		t.Fatalf("a refused move must not create a worktree, remote=%v local=%v", hs.wt.created, localWT.created)
	}
	if sess, _ := st.FindSession("demo"); sess.Project != "" {
		t.Fatalf("a refused move recorded the project %q", sess.Project)
	}
}

func TestALocalSessionJoiningAProjectOnAnotherHostIsWrittenInFrench(t *testing.T) {
	h, _, _, st := handlerWithHosts(t)
	declareProjectHost(t, st)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "demo", Repo: "app"}, nil); err != nil {
		t.Fatal(err)
	}
	h.SetLanguageSource(speaking(i18n.French))
	_, err := h.sessionSetProjectRun(localCtx(), args("name", "demo", "project", "app"))
	want, textErr := h.messages.Text(i18n.French, clitext.ProjectHostNotDeclared, clitext.Params{clitext.ParamProject: "app"})
	if textErr != nil {
		t.Fatal(textErr)
	}
	if !errors.Is(err, projects.ErrHostUnknown) || cli.Localize(h.messages, err, i18n.French).Error() != want {
		t.Fatalf("the refused host = %v, want the French text %q", err, want)
	}
}
