package host

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/terminalcmd"
)

func hostVerbReads() [][]string {
	return [][]string{terminalcmd.SetupCheckPath(), {"setup", "screen"}, {"plugin", verbList}}
}

func pluginChanges() [][]string {
	return [][]string{
		{"plugin", verbAdd, "example.test/acme/beta"},
		{"plugin", "rm", "example.test/acme/beta"},
	}
}

func TestAViewerReadsTheSetupCheckAndThePluginListWhereTheyAreCalled(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:4": "viewer"}), reg)
	for _, args := range hostVerbReads() {
		if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), "chat:4"), args); err != nil {
			t.Fatalf("a viewer was refused %v through the hub: %v", args, err)
		}
		if routing := mountedRoute(t, reg, args); routing.writes || routing.daemon != command.DaemonNone || routing.stateLocked {
			t.Fatalf("%v routed as %+v, want an unlocked read run where it is called", args, routing)
		}
	}
}

func TestOnlyAnOperatorAddsOrRemovesAPluginThroughTheMountedLeaves(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "owner", "chat:2": "operator", "chat:3": "member", "chat:4": "viewer"}), reg)
	for _, args := range pluginChanges() {
		for _, principal := range []string{"chat:1", "chat:2"} {
			if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), principal), args); err != nil {
				t.Fatalf("%s was refused %v through the hub: %v", principal, args[:2], err)
			}
		}
		for _, principal := range []string{"chat:3", "chat:4"} {
			if kind, typed := hubRefusal(contracts.WithPrincipal(context.Background(), principal), h, args); !typed || kind != authz.RefusalNeedsRole {
				t.Fatalf("%s running %v: refusal = %v, want needs-role", principal, args[:2], kind)
			}
		}
	}
}

func TestAPluginChangeIsAnUnlockedWriteOnThePluginResource(t *testing.T) {
	reg := productionRegistry(t)
	for _, args := range pluginChanges() {
		if routing := mountedRoute(t, reg, args[:2]); !routing.writes || routing.daemon != command.DaemonNone || routing.stateLocked {
			t.Fatalf("%v routed as %+v, want an unlocked write run where it is called", args[:2], routing)
		}
		if facts, _ := reg.Index().Mounted(args[:2]); facts.Resource != "plugin" {
			t.Fatalf("%v touches %q, want the plugin resource", args[:2], facts.Resource)
		}
	}
}

func sessionAndSteward(t *testing.T) (*hub, *cli.Registry) {
	t.Helper()
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	return authzHubOver(t, st, reg), reg
}

func TestASessionAndAStewardRunTheSetupCheckAndThePluginList(t *testing.T) {
	h, _ := sessionAndSteward(t)
	for _, args := range hostVerbReads() {
		for _, session := range []string{"revue", "lead"} {
			if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session)), args); err != nil {
				t.Fatalf("session %q was refused %v through the hub: %v", session, args, err)
			}
		}
	}
}

func TestASessionIsNeverAdmittedToTheTerminalOnlyVerbs(t *testing.T) {
	h, _ := sessionAndSteward(t)
	for _, args := range [][]string{{"setup", "run"}, {"plugin", "pin", "example.test/acme/beta"}, {"plugin", "unpin", "example.test/acme/beta"}} {
		if kind, typed := hubRefusal(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), h, args); !typed || kind != authz.RefusalNeverForSession {
			t.Fatalf("a session running %v: refusal = %v, want never-for-session", args[:2], kind)
		}
	}
}

func TestASessionPutsAPluginChangeToTheOperatorWhileAStewardRunsItAnnounced(t *testing.T) {
	h, reg := sessionAndSteward(t)
	for _, args := range pluginChanges() {
		if kind, typed := hubRefusal(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), h, args); !typed || kind != authz.RefusalSessionAlone {
			t.Fatalf("a session running %v: refusal = %v, want session-alone", args[:2], kind)
		}
		request := authz.RequestOf(reg.Index().Verb(args[:2]))
		request.Principal = authz.SessionPrincipal("revue")
		if !authz.Escalable(request, authz.Agent()) {
			t.Fatalf("a session's %v is not put to the operator", args[:2])
		}
		admitted, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), args)
		if err != nil {
			t.Fatalf("a steward was refused %v through the hub: %v", args[:2], err)
		}
		if admitted.Session != "lead" || admitted.Means != admission.Steward {
			t.Fatalf("the steward's %v was admitted as %+v, want a steward act announced under its name", args[:2], admitted)
		}
	}
}

func TestEachHostVerbLeafIsBoundedByTheWaitOfItsChild(t *testing.T) {
	reg := productionRegistry(t)
	cases := []struct {
		path    []string
		wait    time.Duration
		verdict bool
	}{
		{connectStatusPath(), 2 * time.Minute, false},
		{terminalcmd.SetupCheckPath(), 2 * time.Minute, true},
		{[]string{"setup", "screen"}, 2 * time.Minute, false},
		{[]string{"plugin", verbList}, 2 * time.Minute, false},
		{[]string{"plugin", verbAdd}, 15 * time.Minute, false},
		{[]string{"plugin", "rm"}, 15 * time.Minute, false},
	}
	for _, tc := range cases {
		facts, mounted := reg.Index().Mounted(tc.path)
		if !mounted {
			t.Fatalf("%v is not a mounted leaf", tc.path)
		}
		if facts.Wait != tc.wait || facts.Bound != tc.wait || reg.DeclaredBound(tc.path) != tc.wait {
			t.Fatalf("%v waits %v and is bounded at %v, want both at %v", tc.path, facts.Wait, facts.Bound, tc.wait)
		}
		if facts.ExitIsVerdict != tc.verdict {
			t.Fatalf("%v takes a failed exit with output as a verdict: %t, want %t", tc.path, facts.ExitIsVerdict, tc.verdict)
		}
		if !facts.Announced || facts.Self {
			t.Fatalf("%v is announced %t and self %t, want an announced run on another subject", tc.path, facts.Announced, facts.Self)
		}
	}
}

func TestPluginAddAndRemoveTakeTheSameOptionalParameters(t *testing.T) {
	reg := productionRegistry(t)
	add, remove := mountedLeaf(t, reg, []string{"plugin", verbAdd}), mountedLeaf(t, reg, []string{"plugin", "rm"})
	if !slices.Equal(add.Params, remove.Params) {
		t.Fatalf("plugin rm declares %v, plugin add declares %v, want the same parameters", remove.Params, add.Params)
	}
	for _, param := range add.Params {
		if param.Required {
			t.Fatalf("plugin add requires %q, want every parameter optional so the module may be named as a word", param.Name)
		}
	}
	if !slices.ContainsFunc(add.Params, func(param command.Param) bool {
		return param.Name == terminalcmd.ModuleParam && param.ValueRequired
	}) {
		t.Fatalf("plugin add declares no %s value parameter", terminalcmd.ModuleParam)
	}
}

func TestTheDaemonRefusesTheHostFlagForASessionAndAnOperator(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, []state.Session{{Name: "revue"}}, map[string]string{"chat:2": "operator"}), reg)
	host := command.Input{Args: map[string]string{terminalcmd.HostFlagParam: "example.test/acme/host"}}
	session := func(ctx context.Context) context.Context {
		return authz.WithPrincipal(ctx, authz.SessionPrincipal("revue"))
	}
	operator := func(ctx context.Context) context.Context { return contracts.WithPrincipal(ctx, "chat:2") }
	cases := []struct {
		principal func(context.Context) context.Context
		args      []string
	}{
		{session, []string{"plugin", verbList}},
		{operator, []string{"plugin", verbList}},
		{operator, []string{"plugin", verbAdd}},
		{operator, []string{"plugin", "rm"}},
	}
	for _, tc := range cases {
		ctx := tc.principal(context.Background())
		if _, err := h.door.authorize(ctx, tc.args); err != nil {
			t.Fatalf("%v was refused before the daemon ran it: %v", tc.args, err)
		}
		if _, err := reg.Run(ctx, tc.args, host); !errors.Is(err, terminalcmd.ErrHostFlagOnDaemon) {
			t.Fatalf("%v with --host ran on the daemon: %v, want terminalcmd.ErrHostFlagOnDaemon", tc.args, err)
		}
	}
}
