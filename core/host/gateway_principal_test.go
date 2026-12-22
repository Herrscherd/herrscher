package host

import (
	"context"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type gatewayVerb struct {
	family string
	leaf   string
	effect contracts.Effect
	argv   []string
}

func gatewayVerbs() []gatewayVerb {
	return []gatewayVerb{
		{family: "user", leaf: "dm", effect: contracts.EffectWrite, argv: []string{"user", "dm", "--user", "u1", "--text", "hello"}},
		{family: "turn", leaf: "quiet", effect: contracts.EffectWrite, argv: []string{"turn", "quiet"}},
	}
}

func gatewayVerbHub(t *testing.T, seen *string) *hub {
	t.Helper()
	st := authzState(t, []state.Session{{Name: "lead"}}, nil)
	reg := cli.NewRegistry(clitext.NewMessages())
	for _, verb := range gatewayVerbs() {
		family, err := contracts.ParseName(verb.family)
		if err != nil {
			t.Fatal(err)
		}
		leafName, err := contracts.ParseName(verb.leaf)
		if err != nil {
			t.Fatal(err)
		}
		leaf := contracts.Leaf(leafName, verb.effect, func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
			*seen = contracts.PrincipalFrom(ctx)
			return contracts.DataResult("ran"), nil
		}).Access(contracts.ResourceConnection).Help(string(clitext.CmdHelpSessionList))
		if verb.leaf == "dm" {
			leaf = leaf.Param("user", string(clitext.CmdHelpSessionList), true).Param("text", string(clitext.CmdHelpSessionList), true)
		}
		if err := reg.Mount(contracts.PluginRoot(), contracts.Family(family, contracts.RoleOperator, leaf)); err != nil {
			t.Fatal(err)
		}
	}
	return testHub(t, &hub{classOf: noConnectorVerbs, messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, live: make(map[string]liveSession)})
}

func TestASessionAgentReachesAGatewayVerbAsItsSession(t *testing.T) {
	var seen string
	h := gatewayVerbHub(t, &seen)
	for _, verb := range gatewayVerbs() {
		seen = ""
		caller := asSession{disp: h, session: "lead", lang: h.sessionLanguageSource("lead"), messages: clitext.NewMessages()}
		if _, err := caller.Dispatch(t.Context(), verb.argv); err != nil {
			t.Fatalf("session %v: %v", verb.argv, err)
		}
		if seen != "session:lead" {
			t.Fatalf("%v saw principal %q, want session:lead", verb.argv, seen)
		}
	}
}

func TestTheOperatorReachesAGatewayVerbAsLocal(t *testing.T) {
	var seen string
	h := gatewayVerbHub(t, &seen)
	for _, verb := range gatewayVerbs() {
		seen = ""
		operator := asOperator{disp: h, lang: h.textLanguage(), messages: clitext.NewMessages()}
		if _, err := operator.Dispatch(t.Context(), verb.argv); err != nil {
			t.Fatalf("operator %v: %v", verb.argv, err)
		}
		if seen != "local" {
			t.Fatalf("%v saw principal %q, want local", verb.argv, seen)
		}
	}
}
