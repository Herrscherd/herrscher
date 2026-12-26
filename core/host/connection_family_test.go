package host

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type connectionDecision struct {
	verb                                    string
	owner, operator, member, agent, steward bool
}

func connectionDecisions() []connectionDecision {
	return []connectionDecision{
		{verb: "list", owner: true, operator: true},
		{verb: "log", owner: true, operator: true},
		{verb: "add", owner: true, operator: true},
		{verb: "remove", owner: true, operator: true},
		{verb: "revoke", owner: true, operator: true},
		{verb: "default", owner: true, operator: true, member: true},
		{verb: "move", owner: true, operator: true, member: true},
		{verb: "share", owner: true, operator: true, member: true},
		{verb: "unshare", owner: true, operator: true, member: true},
		{verb: "request", owner: true, operator: true, member: true, agent: true},
	}
}

func TestTheConnectionFamilyAdmitsOnlyTheRolesItsLeavesGive(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{
		"chat:owner":                 "owner",
		"chat:operator":              "operator",
		"chat:member":                "member",
		"chat:viewer":                "viewer",
		authz.SessionPrefix + "lead": "steward",
	})
	h := authzHubOver(t, st, reg)
	principals := []struct {
		name    string
		context func() context.Context
		granted func(connectionDecision) bool
	}{
		{"owner", humanContext("chat:owner"), func(d connectionDecision) bool { return d.owner }},
		{"operator", humanContext("chat:operator"), func(d connectionDecision) bool { return d.operator }},
		{"member", humanContext("chat:member"), func(d connectionDecision) bool { return d.member }},
		{"viewer", humanContext("chat:viewer"), func(connectionDecision) bool { return false }},
		{"agent", sessionContext("revue"), func(d connectionDecision) bool { return d.agent }},
		{"steward", sessionContext("lead"), func(d connectionDecision) bool { return d.steward }},
	}
	for _, decision := range connectionDecisions() {
		for _, principal := range principals {
			_, err := h.authorize(principal.context(), []string{nsConnection, decision.verb})
			if admitted := err == nil; admitted != principal.granted(decision) {
				t.Errorf("%s running connection %s: admitted = %v (%v), want %v", principal.name, decision.verb, admitted, err, principal.granted(decision))
			}
		}
	}
}

func humanContext(principal string) func() context.Context {
	return func() context.Context { return contracts.WithPrincipal(context.Background(), principal) }
}

func sessionContext(session string) func() context.Context {
	return func() context.Context {
		return authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session))
	}
}

func TestTheAgentBlockPromisesConnectionRequestAndNothingElseOfTheFamily(t *testing.T) {
	reg := productionRegistry(t)
	specs, err := reg.Specs(i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	pair := CapabilityEnvPair(specs, reg.Index().Verb)
	if !strings.Contains(pair, "connection: request") {
		t.Fatalf("the agent block does not promise connection request: %s", pair)
	}
	for _, refused := range []string{"connection: list", "connection: add", "connection: share"} {
		if strings.Contains(pair, refused) {
			t.Fatalf("the agent block promises %q, which an agent may not run: %s", refused, pair)
		}
	}
}

func TestRemoteConnectionRightRefusalReachesTheClientInTheCallerLanguage(t *testing.T) {
	for _, tc := range []struct {
		tag  string
		lang i18n.Language
	}{
		{tag: "fr", lang: i18n.French},
		{tag: "en", lang: i18n.English},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			store := shareTestStore(t, shareTestConnection)
			linkedGateway(t, store, "operator")
			leases, _ := shareTestRelay(t)
			reg := connectionTestRegistry(t, store, connectionTestCatalog(t), leases, nil)
			h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, st: store, reg: reg, live: make(map[string]liveSession)})
			ctx := clitext.WithCallerLanguage(contracts.WithPrincipal(context.Background(), linkedChatIdentity), tc.tag)
			_, err := h.Dispatch(ctx, []string{"connection", "share", shareTestConnection, "ana"})
			want := clitext.NewMessages().For(tc.lang).Text(clitext.HostFaultConnectionRight, nil)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("client %s refusal = %v, want it to carry the catalog text %q", tc.tag, err, want)
			}
			if noticed, ok := errors.AsType[contracts.NoticeError](err); !ok || noticed.Notice().Code != contracts.CodeAccessRefused {
				t.Fatalf("client %s refusal = %v, want the access refused notice", tc.tag, err)
			}
		})
	}
}
