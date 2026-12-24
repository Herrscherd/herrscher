package host

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func hostRegistry(t *testing.T) (*cli.Registry, *state.State) {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountHostFamily(reg, hostFamily{messages: clitext.NewMessages(), lang: testLanguage(), warn: io.Discard, store: st, layout: testRuntime(t)}); err != nil {
		t.Fatal(err)
	}
	return reg, st
}

func runHostVerb(t *testing.T, reg *cli.Registry, verb string, kv map[string]string) (string, error) {
	t.Helper()
	in := contracts.Input{Args: make(map[string]string)}
	for k, v := range kv {
		in.Args[k] = v
	}
	return plain(reg.Run(context.Background(), []string{"host", verb}, in))
}

func TestHostAddRefusesTheNameLocal(t *testing.T) {
	reg, _ := hostRegistry(t)
	_, err := runHostVerb(t, reg, "add", map[string]string{"name": "local", "ssh": "me@b1", "workspace": "/srv/work"})
	if err == nil || !strings.Contains(err.Error(), "local") {
		t.Fatalf("want a refusal naming local, got %v", err)
	}
}

func TestHostAddNeedsAnSSHTargetAndAnAbsoluteWorkspace(t *testing.T) {
	reg, _ := hostRegistry(t)
	if _, err := runHostVerb(t, reg, "add", map[string]string{"name": "build1", "workspace": "/srv/work"}); err == nil {
		t.Fatal("want a refusal without --ssh")
	}
	if _, err := runHostVerb(t, reg, "add", map[string]string{"name": "build1", "ssh": "me@b1", "workspace": "work"}); err == nil {
		t.Fatal("want a refusal for a relative workspace")
	}
}

func TestHostListNamesLocalEvenWithNoRecords(t *testing.T) {
	reg, _ := hostRegistry(t)
	out, err := runHostVerb(t, reg, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "local") {
		t.Fatalf("list does not name local: %s", out)
	}
}

func TestHostCheckOnAnUnknownHostNamesWhatExists(t *testing.T) {
	reg, st := hostRegistry(t)
	if err := st.AddHost(fleet.Host{AllProjects: true, Name: "build1", SSH: "me@b1"}); err != nil {
		t.Fatal(err)
	}
	_, err := runHostVerb(t, reg, "check", map[string]string{"name": "ghost"})
	if err == nil || !strings.Contains(err.Error(), "build1") {
		t.Fatalf("the refusal does not name what exists: %v", err)
	}
}

func TestHostRmRefusesAHostThatCarriesSessions(t *testing.T) {
	reg, st := hostRegistry(t)
	if err := st.AddHost(fleet.Host{AllProjects: true, Name: "build1", SSH: "me@b1", Workspace: "/srv/work"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", ChannelID: "c1", Host: "build1"}, nil); err != nil {
		t.Fatal(err)
	}
	_, err := runHostVerb(t, reg, "rm", map[string]string{"name": "build1"})
	if err == nil {
		t.Fatal("want a refusal")
	}
	if !strings.Contains(err.Error(), "s1") {
		t.Fatalf("the refusal does not name the session: %v", err)
	}
	if _, ok := st.FindHost("build1"); !ok {
		t.Fatal("the host was removed anyway")
	}
}

func TestHostRmDropsAFreeHost(t *testing.T) {
	reg, st := hostRegistry(t)
	if err := st.AddHost(fleet.Host{AllProjects: true, Name: "build1", SSH: "me@b1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := runHostVerb(t, reg, "rm", map[string]string{"name": "build1"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.FindHost("build1"); ok {
		t.Fatal("the host is still there")
	}
}

func TestHostRmWithNoNameTargetsTheOnlyHostAndIgnoresLocalSessions(t *testing.T) {
	reg, st := hostRegistry(t)
	if err := st.AddHost(fleet.Host{AllProjects: true, Name: "build1", SSH: "me@b1"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "here", ChannelID: "c1"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := runHostVerb(t, reg, "rm", nil); err != nil {
		t.Fatalf("rm with one registered host and no name must target it, got %v", err)
	}
	if _, ok := st.FindHost("build1"); ok {
		t.Fatal("the only registered host must be removed")
	}
}

func TestHostRmIgnoresLocalSessions(t *testing.T) {
	reg, st := hostRegistry(t)
	if err := st.AddHost(fleet.Host{AllProjects: true, Name: "build1", SSH: "me@b1"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "here", ChannelID: "c1"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := runHostVerb(t, reg, "rm", map[string]string{"name": "build1"}); err != nil {
		t.Fatal(err)
	}
}

func TestHostAddRefusesADuplicateNameBeforeAnyRemoteCall(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(fleet.Host{Name: "build1", SSH: "me@first", Workspace: "/srv/work"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	input := contracts.Input{Args: map[string]string{"name": "build1", "ssh": "me@second", "workspace": "/srv/work"}}
	_, err := addHost(ctx, clitext.NewMessages(), testLanguage(), io.Discard, testRuntime(t), runner.NewSSHVersion(), st, input)
	var exists *hostExistsError
	if !errors.As(err, &exists) {
		t.Fatalf("a taken name must be refused before the host is probed, got %v", err)
	}
}

func TestCheckNewHostRefusesAnSSHTargetStartingWithADash(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	err := checkNewHost(st, fleet.Host{Name: "build1", SSH: "-oProxyCommand=x", Workspace: "/srv/work"})
	var refusal fieldRefusalError
	if !errors.As(err, &refusal) || !errors.Is(err, errSSHTargetDash) {
		t.Fatalf("a dash target must be refused as a field value, got %v", err)
	}
	if code := refusal.Notice().Code; code != contracts.CodeInvalidValue {
		t.Fatalf("a dash target must be invalid-value, got %v", code)
	}
}
