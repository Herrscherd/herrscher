package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func connectStatusPath() []string { return []string{"connect", "status"} }

func TestEveryHumanRoleFromViewerUpRunsConnectStatusThroughTheHub(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "owner", "chat:2": "operator", "chat:3": "member", "chat:4": "viewer"}), reg)
	for _, principal := range []string{"chat:1", "chat:2", "chat:3", "chat:4"} {
		if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), principal), connectStatusPath()); err != nil {
			t.Fatalf("%s was refused connect status through the hub: %v", principal, err)
		}
	}
}

func TestAnUnlinkedIdentityIsRefusedConnectStatus(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:4": "viewer"}), reg)
	if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), "chat:9"), connectStatusPath()); !errors.Is(err, admission.ErrIdentityUnlinked) {
		t.Fatalf("an unlinked identity ran connect status or gave %v, want an unlinked identity refused", err)
	}
}

func TestASessionAndAStewardRunConnectStatusDirectly(t *testing.T) {
	h, _ := sessionAndSteward(t)
	if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), connectStatusPath()); err != nil {
		t.Fatalf("a session was refused connect status through the hub: %v", err)
	}
	if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), connectStatusPath()); err != nil {
		t.Fatalf("a steward was refused connect status through the hub: %v", err)
	}
}

func TestConnectStatusIsAnUnlockedReadRunWhereItIsCalled(t *testing.T) {
	reg := productionRegistry(t)
	routing := mountedRoute(t, reg, connectStatusPath())
	if routing.writes || routing.daemon != command.DaemonNone || routing.stateLocked {
		t.Fatalf("connect status routed as %+v, want an unlocked read run where it is called", routing)
	}
}

func TestConnectStatusRunsItsChildThroughTheRealRegistry(t *testing.T) {
	t.Setenv(connectStandInEnv, "1")
	reg := productionRegistry(t)
	res, err := reg.Run(principalCtx(t, authz.LocalPrincipal), connectStatusPath(), command.Input{})
	if err != nil {
		t.Fatalf("connect status through the registry: %v", err)
	}
	text, err := cli.Render(clitext.NewMessages(), res, nil, false, i18n.English)
	if err != nil {
		t.Fatalf("connect status rendering: %v", err)
	}
	if want := "connect status"; text != want {
		t.Fatalf("connect status printed %q, want %q: the child must receive its verb and its output must come back", text, want)
	}
}
