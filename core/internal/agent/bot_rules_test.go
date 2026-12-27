package agent

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
)

func TestBotRuleOfAnAgentWithoutFileIsTheDefault(t *testing.T) {
	store := NewStore(t.TempDir())
	if _, err := store.Create(CreateSpec{Name: "rin"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	rule, err := store.BotRule("rin", "chat")
	if err != nil || rule != bots.DefaultRule() {
		t.Fatalf("rule = %+v, %v; want the default", rule, err)
	}
}

func TestSetBotRuleIsReadBackPerGateway(t *testing.T) {
	store := NewStore(t.TempDir())
	if _, err := store.Create(CreateSpec{Name: "rin"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	want := bots.Rule{Active: false, AnswersTo: bots.Triggers{Private: true}, Hourly: 4}
	if err := store.SetBotRule("rin", "chat", want); err != nil {
		t.Fatalf("set: %v", err)
	}
	got, err := store.BotRule("rin", "chat")
	if err != nil || got != want {
		t.Fatalf("chat = %+v, %v; want %+v", got, err, want)
	}
	other, err := store.BotRule("rin", "other")
	if err != nil || other != bots.DefaultRule() {
		t.Fatalf("other gateway = %+v, %v; want the default", other, err)
	}
}

func TestBotGatewaysListsRuleFilesWithoutTheLedgers(t *testing.T) {
	store := NewStore(t.TempDir())
	if _, err := store.Create(CreateSpec{Name: "rin"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := store.SetBotRule("rin", "chat", bots.DefaultRule()); err != nil {
		t.Fatalf("set: %v", err)
	}
	ledger, err := store.BotLedger("rin", "chat")
	if err != nil {
		t.Fatalf("ledger: %v", err)
	}
	if _, err = ledger.Reserve(bots.DefaultRule(), "someone"); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	gateways, err := store.BotGateways("rin")
	if err != nil || len(gateways) != 1 || gateways[0] != "chat" {
		t.Fatalf("gateways = %v, %v; want [chat]", gateways, err)
	}
}

func TestDirectoryPausesAnAgentSetToInactiveAndDropsItsIgnoredTriggers(t *testing.T) {
	store, dir, _, _ := directoryWith(t, nil)
	if _, err := store.Create(CreateSpec{Name: "rin"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := store.SetBotRule("rin", "chat", bots.Rule{Active: false, AnswersTo: bots.Triggers{Mentions: true}}); err != nil {
		t.Fatalf("set: %v", err)
	}
	voices := dir.AgentVoices("chat")
	if len(voices) != 1 || !voices[0].Paused {
		t.Fatalf("voices = %+v; want rin paused", voices)
	}
	if voices[0].Ignores.Mentions || !voices[0].Ignores.Replies || !voices[0].Ignores.Private {
		t.Fatalf("ignores = %+v; want replies and private ignored", voices[0].Ignores)
	}
}

func TestSetBotRuleRefusesAGatewayThatDoesNotRunAndWritesNothing(t *testing.T) {
	store := NewStore(t.TempDir())
	if _, err := store.Create(CreateSpec{Name: "rin"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	roster := NewRoster(RosterNeeds{Store: store, Gateways: func() []string { return []string{"chat"} }})
	err := roster.SetBotRule("rin", "other", bots.Rule{Active: false})
	if _, refused := errors.AsType[*UnknownBotGatewayError](err); !refused {
		t.Fatalf("err = %v; want an unknown gateway", err)
	}
	rule, err := roster.BotRule("rin", "other")
	if err != nil || rule != bots.DefaultRule() {
		t.Fatalf("rule = %+v, %v; want nothing written", rule, err)
	}
}

func TestLedgerOfADeletedAgentDoesNotRecreateItsFolder(t *testing.T) {
	store := NewStore(t.TempDir())
	if _, err := store.Create(CreateSpec{Name: "rin"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	ledger, err := store.BotLedger("rin", "chat")
	if err != nil {
		t.Fatalf("ledger: %v", err)
	}
	if err := store.Delete("rin"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := ledger.Reserve(bots.DefaultRule(), "someone"); err == nil {
		t.Fatal("reserve on a deleted agent: want an error")
	}
	if _, err := store.BotLedger("rin", "chat"); err == nil {
		t.Fatal("ledger of a deleted agent: want an error")
	}
	if _, found := store.Get("rin"); found {
		t.Fatal("deleted agent came back")
	}
}

func TestSetBotRuleRefusesAnUnknownAgent(t *testing.T) {
	store := NewStore(t.TempDir())
	roster := NewRoster(RosterNeeds{Store: store, Gateways: func() []string { return []string{"chat"} }})
	err := roster.SetBotRule("ghost", "chat", bots.DefaultRule())
	if _, missing := errors.AsType[*NotFoundError](err); !missing {
		t.Fatalf("err = %v; want not found", err)
	}
}
