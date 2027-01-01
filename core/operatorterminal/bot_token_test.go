package operatorterminal

import (
	"context"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/agentcmd"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/vault"
)

const fakeToken = "tok-4242-secret"

type fakeAgents map[string]agent.Agent

func (f fakeAgents) Get(name string) (agent.Agent, bool) {
	found, ok := f[name]
	return found, ok
}

func (f fakeAgents) List() ([]agent.Agent, error) {
	var listed []agent.Agent
	for _, one := range f {
		listed = append(listed, one)
	}
	return listed, nil
}

type tokenReader struct {
	value string
	typed bool
	asked bool
}

func (r *tokenReader) read(string) (string, bool, error) {
	r.asked = true
	return r.value, r.typed, nil
}

func tokenKeeper(t *testing.T, agents fakeAgents, reader *tokenReader, shadowed bool) BotTokenKeeper {
	t.Helper()
	keyring.MockInit()
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	dir := vault.DefaultDir()
	return BotTokenKeeper{
		Messages:  clitext.NewMessages(),
		Language:  i18n.English,
		Gateways:  []string{"discord"},
		Agents:    agents,
		Variables: settings.NewVariables(settings.Places{File: func() string { return "" }, Vault: func() string { return dir }}),
		Read:      reader.read,
		Lookup:    func(string) (string, bool) { return "", shadowed },
	}
}

func arborAgents() fakeAgents {
	return fakeAgents{"arbor": {Name: "arbor"}}
}

func storedTokens(t *testing.T) []string {
	t.Helper()
	names, err := vault.EnvNames(context.Background(), vault.DefaultDir())
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func TestBotTokenKeepsTheTokenUnderItsEnvName(t *testing.T) {
	reader := &tokenReader{value: " " + fakeToken + " ", typed: true}
	keeper := tokenKeeper(t, arborAgents(), reader, false)
	reply, err := keeper.Keep(context.Background(), agentcmd.TerminalToken{Name: "arbor", Gateway: "discord"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(reply, fakeToken) {
		t.Fatalf("the reply shows the token: %q", reply)
	}
	opened, err := vault.Open(context.Background(), vault.DefaultDir())
	if err != nil {
		t.Fatal(err)
	}
	stored, err := opened.Value(vault.EnvName("DISCORD_BOT_TOKEN_ARBOR"))
	if err != nil {
		t.Fatal(err)
	}
	if stored != fakeToken {
		t.Fatalf("stored %q, want the trimmed token", stored)
	}
}

func TestBotTokenRefusesBeforeAskingWhenTheAgentIsUnknown(t *testing.T) {
	reader := &tokenReader{value: fakeToken, typed: true}
	keeper := tokenKeeper(t, arborAgents(), reader, false)
	if _, err := keeper.Keep(context.Background(), agentcmd.TerminalToken{Name: "ghost", Gateway: "discord"}); err == nil {
		t.Fatal("an unknown agent was accepted")
	}
	if reader.asked {
		t.Fatal("the token was asked for an unknown agent")
	}
}

func TestBotTokenRefusesBeforeAskingWhenTheGatewayIsUnknown(t *testing.T) {
	reader := &tokenReader{value: fakeToken, typed: true}
	keeper := tokenKeeper(t, arborAgents(), reader, false)
	if _, err := keeper.Keep(context.Background(), agentcmd.TerminalToken{Name: "arbor", Gateway: "telegram"}); err == nil {
		t.Fatal("an unknown gateway was accepted")
	}
	if reader.asked {
		t.Fatal("the token was asked for an unknown gateway")
	}
}

func TestBotTokenRefusesASharedKeyBeforeAsking(t *testing.T) {
	agents := fakeAgents{"my-agent": {Name: "my-agent"}, "my_agent": {Name: "my_agent"}}
	reader := &tokenReader{value: fakeToken, typed: true}
	keeper := tokenKeeper(t, agents, reader, false)
	_, err := keeper.Keep(context.Background(), agentcmd.TerminalToken{Name: "my-agent", Gateway: "discord"})
	if err == nil {
		t.Fatal("a shared token key was accepted")
	}
	if reader.asked {
		t.Fatal("the token was asked for a shared key")
	}
	if !strings.Contains(err.Error(), "my-agent") || !strings.Contains(err.Error(), "my_agent") {
		t.Fatalf("the refusal does not name both agents: %v", err)
	}
}

func TestBotTokenRefusesUnsafeTokensWithoutWriting(t *testing.T) {
	for _, raw := range []string{"", "   ", "tok en", "tok\x07en"} {
		reader := &tokenReader{value: raw, typed: true}
		keeper := tokenKeeper(t, arborAgents(), reader, false)
		_, err := keeper.Keep(context.Background(), agentcmd.TerminalToken{Name: "arbor", Gateway: "discord"})
		if err == nil {
			t.Fatalf("the token %q was accepted", raw)
		}
		if raw != "" && strings.Contains(err.Error(), raw) {
			t.Fatalf("the refusal shows the token %q", raw)
		}
		if names := storedTokens(t); len(names) != 0 {
			t.Fatalf("a refused token was written: %v", names)
		}
	}
}

func TestBotTokenRefusesWhenNoTerminalTypesIt(t *testing.T) {
	reader := &tokenReader{value: "", typed: false}
	keeper := tokenKeeper(t, arborAgents(), reader, false)
	if _, err := keeper.Keep(context.Background(), agentcmd.TerminalToken{Name: "arbor", Gateway: "discord"}); err == nil {
		t.Fatal("a token not typed at a terminal was accepted")
	}
	if names := storedTokens(t); len(names) != 0 {
		t.Fatalf("nothing should be written: %v", names)
	}
}

func TestBotTokenNamesAShadowingEnvironmentVariable(t *testing.T) {
	reader := &tokenReader{value: fakeToken, typed: true}
	keeper := tokenKeeper(t, arborAgents(), reader, true)
	reply, err := keeper.Keep(context.Background(), agentcmd.TerminalToken{Name: "arbor", Gateway: "discord"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reply, "DISCORD_BOT_TOKEN_ARBOR") || !strings.Contains(reply, "environment") {
		t.Fatalf("the shadowing environment variable is not named: %q", reply)
	}
}

func TestParseTerminalTokenRefusesAnExtraOperandWithoutEchoingIt(t *testing.T) {
	messages := clitext.NewMessages()
	for _, args := range [][]string{
		{"arbor", "discord", fakeToken},
		{"arbor", "discord", "--token=" + fakeToken},
		{"--token=" + fakeToken, "arbor", "discord"},
		{"arbor"},
		{},
	} {
		_, err := agentcmd.ParseTerminalToken(messages, args)
		if err == nil {
			t.Fatalf("args %v were accepted", args)
		}
		if strings.Contains(err.Error(), fakeToken) {
			t.Fatalf("the refusal echoes the token: %v", err)
		}
	}
}

func TestParseTerminalTokenReadsTheAgentAndGateway(t *testing.T) {
	request, err := agentcmd.ParseTerminalToken(clitext.NewMessages(), []string{"Arbor", "discord"})
	if err != nil {
		t.Fatal(err)
	}
	if request != (agentcmd.TerminalToken{Name: "arbor", Gateway: "discord"}) {
		t.Fatalf("got %+v", request)
	}
}

func TestIsBotTokenOnlyForTheTokenVerb(t *testing.T) {
	if !IsBotToken("bot", []string{"token", "arbor", "discord"}) {
		t.Fatal("bot token is not recognised")
	}
	if IsBotToken("bot", []string{"set", "arbor"}) || IsBotToken("connector", []string{"token"}) {
		t.Fatal("another command is taken for bot token")
	}
}
