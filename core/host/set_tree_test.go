package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func setVerbs() [][]string {
	return [][]string{
		{"set", "home", "--channel", "cat1"},
		{"set", "source", "--path", "/src/herrscher"},
		{"set", "lang", "--lang", "fr"},
	}
}

func mountedSetLeaf(t *testing.T, leaf string, daemon *settings.Daemon, spoken languageSource) mountedCommand {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountSettings(reg, clitext.NewMessages(), spoken, daemonSettings(""), offlineLine{}, daemon); err != nil {
		t.Fatalf("the settings commands refused to mount: %v", err)
	}
	return mountedLeaf(t, reg, []string{"set", leaf})
}

func TestOnlyAnOperatorConfiguresTheDaemonThroughTheMountedSetLeaves(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "owner", "chat:2": "operator", "chat:3": "member", "chat:4": "viewer"}), reg)
	for _, args := range setVerbs() {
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
		if routing := mountedRoute(t, reg, args[:2]); !routing.writes || routing.daemon != command.DaemonNone || routing.stateLocked {
			t.Fatalf("%v routed as %+v, want an unlocked write run where it is called", args[:2], routing)
		}
	}
}

func TestASessionPutsASetLeafToTheOperatorAndAStewardRunsIt(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	for _, args := range setVerbs() {
		if kind, typed := hubRefusal(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), h, args); !typed || kind != authz.RefusalSessionAlone {
			t.Fatalf("a session running %v: refusal = %v, want session-alone", args[:2], kind)
		}
		request := authz.RequestOf(reg.Index().Verb(args[:2]))
		request.Principal = authz.SessionPrincipal("revue")
		if !authz.Escalable(request, authz.Agent()) {
			t.Fatalf("a session's %v is not put to the operator", args[:2])
		}
		if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), args); err != nil {
			t.Fatalf("a steward was refused %v through the hub: %v", args[:2], err)
		}
	}
}
