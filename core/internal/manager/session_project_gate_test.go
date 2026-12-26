package manager

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var (
	errProjectRefused = errors.New("project refused by host")
	errReadyCalled    = errors.New("ready called for a refused project")
)

type projectGate struct {
	*fakeHosts

	t       *testing.T
	allowed string
}

func (f *projectGate) CheckProject(name, project string) error {
	if project != f.allowed {
		return errProjectRefused
	}
	return f.fakeHosts.CheckProject(name, project)
}

func (f *projectGate) Ready(context.Context, string) (*state.HostSlot, error) {
	f.t.Error("a session refused for its project must be refused before it waits for a place")
	return nil, errReadyCalled
}

func (f *projectGate) ReadyForSession(ctx context.Context, name, _, _ string) (*state.HostSlot, error) {
	return f.Ready(ctx, name)
}

func TestCreateRefusesAProjectOffTheListBeforeReady(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	world := launchWorld(h)
	useHosts(t, h, &projectGate{fakeHosts: &fakeHosts{name: "box"}, t: t, allowed: "app"})
	_, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan", "host", "box", "project", "secret", "account", "perso"))
	if !errors.Is(err, errProjectRefused) {
		t.Fatalf("a project off the host's list must be refused, got %v", err)
	}
	if len(world.Accounts) != 0 {
		t.Fatalf("the host was asked for the account of a refused project: %v", world.Accounts)
	}
}

func TestResumeRefusesAProjectOffTheListBeforeReady(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "api", Host: "box", Project: "api", Archived: true}, nil); err != nil {
		t.Fatal(err)
	}
	useHosts(t, h, &projectGate{fakeHosts: &fakeHosts{name: "box"}, t: t, allowed: "app"})
	sup.started = nil
	_, err := h.sessionResumeRun(localCtx(), args("name", "api"))
	if !errors.Is(err, errProjectRefused) {
		t.Fatalf("a resume of a session whose project the host no longer takes must be refused, got %v", err)
	}
	if sess, _ := st.FindSession("api"); !sess.Archived {
		t.Fatal("a refused resume must leave the session archived")
	}
	if len(sup.started) != 0 {
		t.Fatalf("a refused resume must not start the child, started %v", sup.started)
	}
}
