package operatorterminal

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
	"github.com/Herrscherd/herrscher/core/terminalcmd"
)

func provisioned() fleet.Host {
	const name = "build1"
	return fleet.Host{AllProjects: true, Name: name, SSH: "me@" + name, HostKey: "SHA256:0123456789abcdefghijklmnopqrstuvwxyzABCDEFG", KnownHosts: "/nowhere/known_hosts", Workspace: "/srv/work", Bin: "/srv/bin/herrscher"}
}

func writeStateHost(t *testing.T, host fleet.Host) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", dir)
	persisted, err := json.Marshal(map[string][]fleet.Host{"hosts": {host}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.json"), persisted, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAccountLoginRunsTheCommandOfTheHostOnATerminal(t *testing.T) {
	writeStateHost(t, provisioned())
	login, err := LoginOn(t.Context(), runtimetest.Layout(t), clitext.NewMessages(), "build1", backendfixture.Kind, "perso")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-t", "--", "me@build1", "exec '/srv/bin/herrscher' 'account' 'add' '" + backendfixture.Kind + "' 'perso'"}
	if tail := login.Args[len(login.Args)-len(want):]; !slices.Equal(tail, want) {
		t.Fatalf("argv ends with %q, want %q", tail, want)
	}
}

func TestAccountLoginRefusesAHostThatIsNotRegistered(t *testing.T) {
	writeStateHost(t, provisioned())
	_, err := LoginOn(t.Context(), runtimetest.Layout(t), clitext.NewMessages(), "build2", backendfixture.Kind, "perso")
	if refusal, found := errors.AsType[*fleet.NotFoundError](err); !found || refusal.Name != "build2" {
		t.Fatalf("error %v, want build2 refused as unknown", err)
	}
}

func TestAccountLoginRefusesAHostWhoseKeyIsNotPinned(t *testing.T) {
	unpinned := provisioned()
	unpinned.HostKey = ""
	writeStateHost(t, unpinned)
	_, err := LoginOn(t.Context(), runtimetest.Layout(t), clitext.NewMessages(), "build1", backendfixture.Kind, "perso")
	if !errors.Is(err, fleet.ErrKeyPinMissing) {
		t.Fatalf("error %v, want fleet.ErrKeyPinMissing", err)
	}
}

func TestAccountLoginOnAHostWithoutHerrscherNamesTheRemedy(t *testing.T) {
	unprovisioned := provisioned()
	unprovisioned.Bin = ""
	writeStateHost(t, unprovisioned)
	_, err := LoginOn(t.Context(), runtimetest.Layout(t), clitext.NewMessages(), "build1", backendfixture.Kind, "perso")
	if err == nil || !strings.Contains(err.Error(), "host provision build1") {
		t.Fatalf("error %v, want the command that provisions the host", err)
	}
}

func TestAccountAddReadsTheHostNextToTheVendorAndTheName(t *testing.T) {
	var received command.Input
	runs := refusedRuns(t)
	runs[terminalcmd.Key(terminalcmd.FamilyAccount, terminalcmd.VerbAdd)] = func(_ context.Context, input command.Input) (contracts.Result, error) {
		received = input
		return contracts.Result{}, nil
	}
	reg, err := NewRegistry(clitext.NewMessages(), runs, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Dispatch(authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal}), []string{terminalcmd.FamilyAccount, terminalcmd.VerbAdd, backendfixture.Kind, "perso", "--" + terminalcmd.AccountHostParam, "build1"}); err != nil {
		t.Fatal(err)
	}
	if got := received.Get(terminalcmd.AccountHostParam); got != "build1" || !slices.Equal(received.Rest, []string{backendfixture.Kind, "perso"}) {
		t.Fatalf("read host %q and arguments %q", got, received.Rest)
	}
}
