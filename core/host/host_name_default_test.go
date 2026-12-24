package host

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestRmWithoutANameTargetsTheOnlyRegisteredHost(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work"}); err != nil {
		t.Fatal(err)
	}
	reg := hostRegistryAt(t, st, testRuntime(t))
	if _, err := runHostVerb(t, reg, "rm", nil); err != nil {
		t.Fatalf("rm with one registered host and no name must remove it, got %v", err)
	}
	if _, ok := st.FindHost("build1"); ok {
		t.Fatal("the only registered host must be the one removed")
	}
}

func TestRmWithoutANameNamesTheCommandWhenSeveralHostsAreRegistered(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, name := range []string{"build1", "build2"} {
		if err := st.AddHost(fleet.Host{AllProjects: true, Name: name, SSH: "me@" + name, Workspace: "/srv/work"}); err != nil {
			t.Fatal(err)
		}
	}
	reg := hostRegistryAt(t, st, testRuntime(t))
	_, err := runHostVerb(t, reg, "rm", nil)
	if err == nil {
		t.Fatal("rm without a name must refuse when several hosts are registered")
	}
	for _, want := range []string{"herrscher host rm --name <name>", "build1", "build2"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal must contain %q, got %q", want, err.Error())
		}
	}
	if _, ok := st.FindHost("build1"); !ok {
		t.Fatal("a refused removal must leave every host registered")
	}
}

func TestRmListsTheCloseCommandOfEachCarriedSession(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work"}); err != nil {
		t.Fatal(err)
	}
	for _, session := range []string{"alpha", "beta"} {
		if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: session, ChannelID: "c1", Incarnation: session, Host: "build1"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	reg := hostRegistryAt(t, st, testRuntime(t))
	_, err := runHostVerb(t, reg, "rm", map[string]string{paramName: "build1"})
	if err == nil {
		t.Fatal("a host that carries sessions must not be removed")
	}
	for _, want := range []string{"herrscher session close --name alpha", "herrscher session close --name beta"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal must contain %q, got %q", want, err.Error())
		}
	}
}
