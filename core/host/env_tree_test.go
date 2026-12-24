package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/memory/memorycmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func mountEnvFamily(t *testing.T, reg *cli.Registry, envFile string, notices *noticeSlot) {
	t.Helper()
	node, err := envFamilyNode(clitext.NewMessages(), fixedLanguage(i18n.English), func() string { return envFile }, newEditLock(), notices)
	if err != nil {
		t.Fatalf("the env family refused to build: %v", err)
	}
	if err := reg.MountNative(node); err != nil {
		t.Fatalf("the env family refused to mount: %v", err)
	}
}

func envGet() []string { return []string{nsEnv, "get"} }

func envRequest() []string { return []string{nsEnv, "request", "--key", "GATEWAY_BOT_TOKEN"} }

func envOperatorWrites() [][]string {
	return [][]string{
		{nsEnv, "set", "--key", "HERRSCHER_BACKEND", "--value", "cedar"},
		{nsEnv, "unset", "--key", "HERRSCHER_BACKEND"},
	}
}

func TestAViewerReadsTheMountedEnvAndAMemberOnlyRequestsAVariable(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "viewer", "chat:2": "member"}), reg)
	viewer, member := contracts.WithPrincipal(context.Background(), "chat:1"), contracts.WithPrincipal(context.Background(), "chat:2")
	if _, err := h.authorize(viewer, envGet()); err != nil {
		t.Fatalf("a viewer was refused env get through the hub: %v", err)
	}
	if routing := mountedRoute(t, reg, envGet()); routing.writes || routing.daemon != contracts.DaemonNone {
		t.Fatalf("env get routed as %+v, want a read run where it is called", routing)
	}
	if kind, typed := hubRefusal(viewer, h, envRequest()); !typed || kind != authz.RefusalNeedsRole {
		t.Fatalf("a viewer requesting a variable: refusal = %v, want needs-role", kind)
	}
	if _, err := h.authorize(member, envRequest()); err != nil {
		t.Fatalf("a member was refused env request through the hub: %v", err)
	}
	for _, args := range envOperatorWrites() {
		if kind, typed := hubRefusal(member, h, args); !typed || kind != authz.RefusalNeedsRole {
			t.Fatalf("a member running %v: refusal = %v, want needs-role", args[:2], kind)
		}
	}
}

func TestOnlyAnOperatorSetsAndUnsetsAVariableThroughTheMountedEnvLeaves(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "owner", "chat:2": "operator"}), reg)
	for _, args := range envOperatorWrites() {
		for _, principal := range []string{"chat:1", "chat:2"} {
			if _, err := h.authorize(contracts.WithPrincipal(context.Background(), principal), args); err != nil {
				t.Fatalf("%s was refused %v through the hub: %v", principal, args[:2], err)
			}
		}
		if routing := mountedRoute(t, reg, args[:2]); !routing.writes || routing.daemon != contracts.DaemonNone || routing.stateLocked {
			t.Fatalf("%v routed as %+v, want an unlocked write run where it is called", args[:2], routing)
		}
	}
}

func TestASessionAndAStewardPutAnEnvWriteToTheOperator(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	for _, args := range envOperatorWrites() {
		for _, session := range []struct {
			name   string
			holder authz.Holder
		}{{"revue", authz.Agent()}, {"lead", authz.Steward()}} {
			if kind, typed := hubRefusal(authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session.name)), h, args); !typed || kind != authz.RefusalSessionAlone {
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

func TestASessionReadsEnvAndRequestsAVariableWithoutAnAnnouncedRun(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	for _, session := range []string{"revue", "lead"} {
		ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session))
		if _, err := h.authorize(ctx, envGet()); err != nil {
			t.Fatalf("session %q was refused env get through the hub: %v", session, err)
		}
		admitted, err := h.authorize(ctx, envRequest())
		if err != nil {
			t.Fatalf("session %q was refused env request through the hub: %v", session, err)
		}
		if admitted.session != "" {
			t.Fatalf("session %q's env request was admitted as %+v, want a run the session is not told about", session, admitted)
		}
	}
	if !authz.Writes(authz.RequestOf(reg.Index().Verb(envRequest()[:2]))) {
		t.Fatal("env request, which leaves a request pending, counts as a read")
	}
}

func TestASessionRunningAnAnnouncedMountedWriteIsAdmittedUnderItsName(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}}, nil)
	h := authzHubOver(t, st, reg)
	record := []string{memorycmd.FamilyName, "record", "--key", "facts/a", "--kind", "decision"}
	if _, mounted := reg.Index().Mounted(record[:2]); !mounted {
		t.Fatal("memory record is not a mounted leaf, the test proves nothing about mounted writes")
	}
	admitted, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), record)
	if err != nil {
		t.Fatalf("the session was refused memory record through the hub: %v", err)
	}
	if admitted.session != "revue" || admitted.how != admittedDirect {
		t.Fatalf("the session's memory record was admitted as %+v, want a direct run announced under its name", admitted)
	}
}
