package sessionstore

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/rewind"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type launched struct {
	specs   []gateway.CreateSession
	vendors []string
}

func (l *launched) CreateCoordinated(_ context.Context, spec gateway.CreateSession, vendor, _ string) (contracts.Result, error) {
	l.specs = append(l.specs, spec)
	l.vendors = append(l.vendors, vendor)
	return contracts.Result{}, nil
}

func (*launched) Close(context.Context, string, bool) (contracts.Result, error) {
	return contracts.Result{}, nil
}

func (*launched) RestartWithResume(string, string) error { return nil }

func storeWithAlpha(t *testing.T) *state.State {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	alpha := state.Session{
		Person: authz.LocalPersonID, Name: "alpha", ChannelID: "c1", Project: "site", Agent: "rin",
		Cmd: "banyan --print", Vendor: "banyan", ModelID: "opal-5", Host: "box", Worktree: "/ws/site/alpha", ResumeToken: "tok",
	}
	if err := store.AddSessionInSlot(alpha, nil); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestARecordedSessionIsFoundAsItIsRewound(t *testing.T) {
	store := storeWithAlpha(t)
	recorded, _ := store.FindSession("alpha")
	rewound := Rewound{Store: store}
	got, err := rewound.Find("alpha")
	want := rewind.Session{
		Name: "alpha", Key: recorded.Incarnation, Worktree: "/ws/site/alpha", Remote: true, Dir: "/ws/site/alpha",
		Vendor: "banyan", Model: "opal-5", Command: "banyan --print", ResumeToken: "tok",
	}
	if err != nil || got != want {
		t.Fatalf("session = %+v, err = %v, want %+v", got, err, want)
	}
	if _, err = rewound.Find("ghost"); !isNotFound(err, "ghost") {
		t.Fatalf("err = %v, want ghost not found", err)
	}
}

func isNotFound(err error, name string) bool {
	missing, found := errors.AsType[*roster.NotFoundError](err)
	return found && missing.Name == name
}

func TestAForkLaunchesWithWhatItsSourceRecords(t *testing.T) {
	launcher := &launched{}
	rewinder := Rewinder{Store: storeWithAlpha(t), Launcher: launcher}
	if err := rewinder.Fork(t.Context(), "alpha", "alpha-fork", "c0ffee"); err != nil {
		t.Fatal(err)
	}
	if len(launcher.specs) != 1 || !slices.Equal(launcher.vendors, []string{"banyan"}) {
		t.Fatalf("launched %+v on %v, want one session on banyan", launcher.specs, launcher.vendors)
	}
	spec := launcher.specs[0]
	if spec.Name != "alpha-fork" || spec.Project != "site" || spec.Cmd != "banyan --print" || spec.Agent != "rin" || spec.Base != "c0ffee" || !spec.TerminalOnly {
		t.Fatalf("launched %+v, want alpha-fork on site from c0ffee with what alpha records", spec)
	}
	if err := rewinder.Fork(t.Context(), "ghost", "copy", ""); !isNotFound(err, "ghost") || len(launcher.specs) != 1 {
		t.Fatalf("err = %v after %d launches, want ghost not found and no other launch", err, len(launcher.specs))
	}
}
