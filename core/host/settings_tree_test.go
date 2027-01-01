package host

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func settingsDescribe() []string {
	return []string{nsSettings, "describe", "--plugin", "fixture"}
}

func settingsGet() []string { return []string{nsSettings, "get", "--plugin", "fixture"} }

func settingsSet() []string {
	return []string{nsSettings, "set", "--plugin", "fixture", "--key", "port", "--value", "9000"}
}

func TestEachHumanRoleReachesTheSettingsLeavesItsRoleCovers(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "viewer", "chat:2": "member", "chat:3": "operator", "chat:4": "owner"}), reg)
	cases := []struct {
		principal string
		reads     bool
		writes    bool
	}{
		{"chat:1", false, false},
		{"chat:2", true, false},
		{"chat:3", true, false},
		{"chat:4", true, true},
	}
	for _, tc := range cases {
		ctx := contracts.WithPrincipal(context.Background(), tc.principal)
		if _, err := h.door.authorize(ctx, settingsDescribe()); err != nil {
			t.Fatalf("%s was refused settings describe through the hub: %v", tc.principal, err)
		}
		wantSettingsDecision(ctx, t, h, settingsGet(), tc.reads)
		wantSettingsDecision(ctx, t, h, settingsSet(), tc.writes)
	}
}

func wantSettingsDecision(ctx context.Context, t *testing.T, h *hub, args []string, permits bool) {
	t.Helper()
	kind, refused := hubRefusal(ctx, h, args)
	if permits && refused {
		t.Fatalf("%s was refused %v through the hub: %v", contracts.PrincipalFrom(ctx), args[:2], kind)
	}
	if !permits && kind != authz.RefusalNeedsRole {
		t.Fatalf("%s running %v: refusal = %v, want needs-role", contracts.PrincipalFrom(ctx), args[:2], kind)
	}
}

func TestTheSettingsLeavesRunWhereTheyAreCalledAndOnlySetWrites(t *testing.T) {
	reg := productionRegistry(t)
	for _, args := range [][]string{settingsDescribe(), settingsGet(), settingsSet()} {
		routing := mountedRoute(t, reg, args[:2])
		if routing.writes != (args[1] == "set") || routing.daemon != command.DaemonNone || routing.stateLocked {
			t.Fatalf("%v routed as %+v, want an unlocked run where it is called, writing only for set", args[:2], routing)
		}
	}
}

func TestNoSessionNorStewardReadsOrSetsAPluginSettingEvenByApproval(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	for _, session := range []struct {
		name   string
		holder authz.Holder
	}{{"revue", authz.Agent()}, {"lead", authz.Steward()}} {
		ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session.name))
		if _, err := h.door.authorize(ctx, settingsDescribe()); err != nil {
			t.Fatalf("session %q was refused settings describe through the hub: %v", session.name, err)
		}
		for _, args := range [][]string{settingsGet(), settingsSet()} {
			if kind, typed := hubRefusal(ctx, h, args); !typed || kind != authz.RefusalNeverForSession {
				t.Fatalf("session %q running %v: refusal = %v, want never-for-session", session.name, args[:2], kind)
			}
			request := authz.RequestOf(reg.Index().Verb(args[:2]))
			request.Principal = authz.SessionPrincipal(session.name)
			if authz.Escalable(request, session.holder) {
				t.Fatalf("session %q may put %v to the operator", session.name, args[:2])
			}
		}
	}
}

func TestASessionSettingAPluginSettingThroughTheHubWritesNothing(t *testing.T) {
	envFile := useEnvState(t)
	reg := cli.NewRegistry(clitext.NewMessages())
	mountSettingsAt(t, reg, envFile, offlineLine{}, plugin.Plugin{Manifest: contracts.Manifest{
		Kind:   "fixture",
		Config: []contracts.Setting{{Key: "port", Env: "HERRSCHER_FIXTURE_PORT", Kind: contracts.SettingNumber}},
	}})
	h := authzHubOver(t, authzState(t, []state.Session{{Name: "revue"}}, nil), reg)
	_, err := h.Dispatch(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), settingsSet())
	refusal, typed := errors.AsType[*admission.DeniedError](err)
	if !typed || refusal.Refusal.Kind != authz.RefusalNeverForSession {
		t.Fatalf("a session setting a plugin setting through the hub: err = %v, want a never-for-session refusal", err)
	}
	if _, statErr := os.Stat(envFile); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("a session wrote the env file: %v", statErr)
	}
}
