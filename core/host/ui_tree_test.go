package host

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func mountedUIRegistry(t *testing.T) (*cli.Registry, *hub, *state.State) {
	t.Helper()
	ctx := t.Context()
	st := authzState(t, nil, map[string]string{"chat:2": "operator"})
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	options := Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English}
	reg, _, err := buildRegistry(ctx, Deps{}, options, st, sup, "", nil, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	return reg, authzHubOver(t, st, reg), st
}

func mountedLeaf(t *testing.T, reg *cli.Registry, path []string) contracts.Cmd {
	t.Helper()
	commands := reg.Commands()
	for index := range commands {
		if slices.Equal(commands[index].Path, path) {
			return commands[index]
		}
	}
	t.Fatalf("%v is not mounted", path)
	return contracts.Cmd{}
}

func TestAnUnlinkedGatewayGivenArgumentsForAMountedLeafGetsTheTreeRefusal(t *testing.T) {
	reg, h, _ := mountedUIRegistry(t)
	gateway := contracts.WithPrincipal(context.Background(), "chat:9")
	for _, args := range [][]string{{"ui", "prefs", "set"}, {"ui", "prefs", "set", "--bogus"}} {
		if _, err := reg.Dispatch(context.Background(), args); err == nil {
			t.Fatalf("%v parses, the test proves nothing about unparseable arguments", args)
		}
		if _, err := h.authorize(gateway, args); !errors.Is(err, errIdentityUnlinked) {
			t.Fatalf("%v gave %v, want errIdentityUnlinked before its arguments are analysed", args, err)
		}
	}
}

func TestTheDeviceAuditKeepsTheVerbOfAMountedLeafGivenArgumentsItCannotParse(t *testing.T) {
	reg, h, _ := mountedUIRegistry(t)
	args := []string{"ui", "prefs", "set", "--bogus"}
	if _, err := reg.Dispatch(context.Background(), args); err == nil {
		t.Fatal("the arguments parse, the test proves nothing about unparseable arguments")
	}
	call, err := h.beginDeviceCall(deviceIdentity{principal: authz.Principal{ID: "chat:2"}, route: pairingRouteLocal}, args)
	if err != nil {
		t.Fatalf("beginDeviceCall: %v", err)
	}
	if call.verb != "ui" || call.subverb != "prefs" {
		t.Fatalf("the device audit recorded %q %q for a mounted leaf, want ui prefs", call.verb, call.subverb)
	}
}

func TestMountedLeafRouteIsReadFromItsNode(t *testing.T) {
	reg, _, _ := mountedUIRegistry(t)
	for _, tc := range []struct {
		path   []string
		writes bool
	}{
		{[]string{"ui", "prefs", "get"}, false},
		{[]string{"ui", "prefs", "set"}, true},
		{[]string{"ui", "prefs", "reset"}, true},
		{[]string{"ui", "apps", "list"}, false},
		{[]string{"ui", "apps", "delete"}, true},
	} {
		route := commandRouteOf(reg.Index(), mountedLeaf(t, reg, tc.path))
		if route.daemon != contracts.DaemonNone || route.stateLocked || route.writes != tc.writes {
			t.Fatalf("%v routed as %+v, want daemon none, unlocked, writes %v", tc.path, route, tc.writes)
		}
	}
}

func mountWriteProbe(t *testing.T, reg *cli.Registry, family string, run func(context.Context, contracts.Input) (contracts.Result, error)) {
	t.Helper()
	root, err := contracts.ParseName(family)
	if err != nil {
		t.Fatal(err)
	}
	write, err := contracts.ParseName("write")
	if err != nil {
		t.Fatal(err)
	}
	node := contracts.Family(root, contracts.RoleMember, contracts.Leaf(write, contracts.EffectWrite, run).Daemon(contracts.DaemonIfRunning))
	if err := reg.Mount(contracts.Native(), node); err != nil {
		t.Fatalf("mount %s: %v", family, err)
	}
}

func TestTheForwarderTakesAMountedDaemonLeafThroughTheHub(t *testing.T) {
	reg, h, _ := mountedUIRegistry(t)
	ran := false
	mountWriteProbe(t, reg, "probe", func(context.Context, contracts.Input) (contracts.Result, error) {
		ran = true
		return contracts.Result{}, nil
	})
	var forwarded []string
	forwardDaemonOwnedCommands(reg, RuntimeLayout{}, "inst", func(_ context.Context, _ string, argv []string) (string, bool, error) {
		forwarded = argv
		return "forwarded", true, nil
	}, false)
	linked := contracts.WithPrincipal(context.Background(), "chat:2")
	if _, err := h.Dispatch(linked, []string{"probe", "write"}); err != nil {
		t.Fatalf("probe write through the hub: %v", err)
	}
	if ran {
		t.Fatal("a daemon-routed mounted leaf ran locally instead of being forwarded")
	}
	if !slices.Equal(forwarded, []string{"probe", "write"}) {
		t.Fatalf("the forwarder received %v, want probe write", forwarded)
	}
}

func TestTheSessionWriteGuardRefusesAMountedSessionWriteThroughTheHub(t *testing.T) {
	reg, h, _ := mountedUIRegistry(t)
	ran := false
	mountWriteProbe(t, reg, "session", func(context.Context, contracts.Input) (contracts.Result, error) {
		ran = true
		return contracts.Result{}, nil
	})
	refusal := errors.New("refused without an instance")
	refuseSessionWritesWithoutInstance(reg, refusal)
	linked := contracts.WithPrincipal(context.Background(), "chat:2")
	if _, err := h.Dispatch(linked, []string{"session", "write"}); !errors.Is(err, refusal) {
		t.Fatalf("session write through the hub gave %v, want the write guard refusal", err)
	}
	if ran {
		t.Fatal("a session write of a mounted leaf ran past the write guard")
	}
}

func TestTheErrorLocalizerTranslatesAMountedUILeafError(t *testing.T) {
	reg, _, st := mountedUIRegistry(t)
	localizeCommandErrors(newHostMessages(), clitext.NewMessages(), reg, st, newOperatorLanguage(i18n.French))
	_, err := reg.Run(context.Background(), []string{"ui", "prefs", "get"}, contracts.Input{})
	if !errors.Is(err, errUIProfileNoPerson) {
		t.Fatalf("ui prefs get gave %v, want the no-person refusal", err)
	}
	if err.Error() == errUIProfileNoPerson.Error() {
		t.Fatal("the error of a mounted ui leaf was not localized to the operator language")
	}
}

func TestTheStartupCheckAcceptsTheUIKeysAndRefusesAListedMountedPath(t *testing.T) {
	reg, _, _ := mountedUIRegistry(t)
	texts, err := clitext.LoadHostTexts()
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Index().Check(authz.LegacyPaths(), texts); err != nil {
		t.Fatalf("the startup check refused the mounted ui family: %v", err)
	}
	if err := reg.Index().Check([][]string{{"ui", "apps"}}, texts); err == nil {
		t.Fatal("a path both listed and mounted passed the startup check")
	}
}

func TestAnUnlinkedGatewayIsRefusedAtTheHubForAMountedUILeaf(t *testing.T) {
	_, h, _ := mountedUIRegistry(t)
	gateway := contracts.WithPrincipal(context.Background(), "chat:9")
	if _, err := h.Dispatch(gateway, []string{"ui", "catalog"}); !errors.Is(err, errIdentityUnlinked) {
		t.Fatalf("an unlinked gateway ran ui catalog through the hub: %v, want errIdentityUnlinked", err)
	}
}

func TestTheProductionRegistryStartsWithTheUIFamilyMounted(t *testing.T) {
	options := Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English, Warnings: io.Discard}
	reg, err := NewRegistry(t.Context(), clitext.NewMessages(), NewMessages(), nil, options)
	if err != nil {
		t.Fatalf("the production registry refused to start: %v", err)
	}
	if _, mounted := reg.Index().Mounted([]string{"ui", "prefs", "set"}); !mounted {
		t.Fatal("ui prefs set is not mounted in the production registry")
	}
}
