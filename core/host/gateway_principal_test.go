package host

import (
	"context"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declare"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type gatewayVerb struct {
	path  []string
	level contracts.Level
	argv  []string
}

func gatewayVerbs() []gatewayVerb {
	return []gatewayVerb{
		{path: []string{"user", "dm"}, level: contracts.LevelSend, argv: []string{"user", "dm", "--user", "u1", "--text", "hello"}},
		{path: []string{"turn", "quiet"}, level: contracts.LevelWrite, argv: []string{"turn", "quiet"}},
	}
}

func gatewayVerbHub(t *testing.T, seen *string) *hub {
	t.Helper()
	st := authzState(t, []state.Session{{Name: "lead"}}, nil)
	reg := cli.NewRegistry(clitext.NewMessages())
	for _, verb := range gatewayVerbs() {
		builder := contracts.New(verb.path...).Access(contracts.ResourceConnection, verb.level).Help("gateway verb")
		if len(verb.path) == 2 && verb.path[0] == "user" {
			builder = builder.Param("user", "user id", true).Param("text", "text", true)
		}
		cmd := declare.Cmd(builder.Do(func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
			*seen = contracts.PrincipalFrom(ctx)
			return contracts.DataResult("ran"), nil
		}))
		if err := reg.Add(cmd); err != nil {
			t.Fatal(err)
		}
		reg.MarkContributed(verb.path)
	}
	return testHub(t, &hub{messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, live: make(map[string]liveSession)})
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
