package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func mountConfigFamily(t *testing.T, reg *cli.Registry, configFile string) {
	t.Helper()
	node, err := configFamilyNode(clitext.NewMessages(), fixedLanguage(i18n.English), func() string { return configFile }, newEditLock())
	if err != nil {
		t.Fatalf("the config family refused to build: %v", err)
	}
	if err := mountNative(reg, node); err != nil {
		t.Fatalf("the config family refused to mount: %v", err)
	}
}

func configGet() []string { return []string{nsConfig, "get"} }

func configOperatorWrites() [][]string {
	return [][]string{
		{nsConfig, "set", "--key", "language", "--value", "fr"},
		{nsConfig, "unset", "--key", "language"},
	}
}

func TestAViewerReadsTheMountedConfigAndAMemberEditsNothing(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "viewer", "chat:2": "member"}), reg)
	viewer, member := contracts.WithPrincipal(context.Background(), "chat:1"), contracts.WithPrincipal(context.Background(), "chat:2")
	if _, err := h.authorize(viewer, configGet()); err != nil {
		t.Fatalf("a viewer was refused config get through the hub: %v", err)
	}
	if routing := commandRouteOf(reg.Index(), mountedLeaf(t, reg, configGet())); routing.writes || routing.daemon != contracts.DaemonNone {
		t.Fatalf("config get routed as %+v, want a read run where it is called", routing)
	}
	for _, args := range configOperatorWrites() {
		for _, ctx := range []context.Context{viewer, member} {
			if kind, typed := hubRefusal(ctx, h, args); !typed || kind != authz.RefusalNeedsRole {
				t.Fatalf("%s running %v: refusal = %v, want needs-role", contracts.PrincipalFrom(ctx), args[:2], kind)
			}
		}
	}
}

func TestOnlyAnOperatorSetsAndUnsetsAKeyThroughTheMountedConfigLeaves(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "owner", "chat:2": "operator"}), reg)
	for _, args := range configOperatorWrites() {
		for _, principal := range []string{"chat:1", "chat:2"} {
			if _, err := h.authorize(contracts.WithPrincipal(context.Background(), principal), args); err != nil {
				t.Fatalf("%s was refused %v through the hub: %v", principal, args[:2], err)
			}
		}
		if routing := commandRouteOf(reg.Index(), mountedLeaf(t, reg, args[:2])); !routing.writes || routing.daemon != contracts.DaemonNone || routing.stateLocked {
			t.Fatalf("%v routed as %+v, want an unlocked write run where it is called", args[:2], routing)
		}
	}
}

func TestASessionAndAStewardReadConfigAndPutAnEditToTheOperator(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	for _, session := range []struct {
		name   string
		holder authz.Holder
	}{{"revue", authz.Agent()}, {"lead", authz.Steward()}} {
		ctx := withSessionPrincipal(context.Background(), session.name)
		if _, err := h.authorize(ctx, configGet()); err != nil {
			t.Fatalf("session %q was refused config get through the hub: %v", session.name, err)
		}
		for _, args := range configOperatorWrites() {
			if kind, typed := hubRefusal(ctx, h, args); !typed || kind != authz.RefusalSessionAlone {
				t.Fatalf("session %q running %v: refusal = %v, want session-alone", session.name, args[:2], kind)
			}
			request := authz.RequestOf(reg.Index().Verb(args[:2]))
			request.Principal = authz.SessionPrincipal(session.name)
			if !authz.Escalable(request, session.holder) {
				t.Fatalf("session %q's %v is not put to the operator", session.name, args[:2])
			}
		}
	}
}
