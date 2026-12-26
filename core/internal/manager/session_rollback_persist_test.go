package manager

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/statesavestest"
)

func TestARollbackThatCannotPersistIsReported(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.json")
	st := state.NewState(path)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "beta", ChannelID: "42", Type: "text", Vendor: "banyan"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetBackendTarget("beta", "cedar", "", ""); err != nil {
		t.Fatal(err)
	}
	statesavestest.Block(t, path)
	sup := &fakeSup{}
	h := handlerOver(t, homesOf(home.Needs{Home: &fakeChannelAdmin{}}), sup, &fakeWT{path: t.TempDir(), scratchBase: t.TempDir()}, st)

	err := h.rollbackSwitch("beta", "banyan", "", "", "")
	if err == nil {
		t.Fatal("a rollback whose target could not be saved reported success")
	}
	if len(sup.restarted) != 1 {
		t.Fatalf("the rollback did not restart the session: restarted=%d", len(sup.restarted))
	}
}
