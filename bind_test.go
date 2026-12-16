package main

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/host"
)

type talker struct{}

func (talker) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: "fake", Category: contracts.CategoryGateway}
}

func (talker) Post(context.Context, contracts.Conversation, string) (contracts.MessageID, error) {
	return "", nil
}

func (talker) Reply(context.Context, contracts.Conversation, contracts.MessageID, string) (contracts.MessageID, error) {
	return "", nil
}

func (talker) React(context.Context, contracts.Conversation, contracts.MessageID, string) error {
	return nil
}

func (talker) Menu(context.Context, contracts.Conversation, contracts.MessageID, string, []contracts.Choice) error {
	return nil
}

func (talker) Commands() []contracts.Cmd {
	return []contracts.Cmd{mustCmd(contracts.New("channel", "read").Help("fake").Do(
		func(context.Context, contracts.Input) (contracts.Result, error) {
			return contracts.DataResult("ok"), nil
		},
	))}
}

type operatorTalker struct{ talker }

func (operatorTalker) PostNoticeForOperator(context.Context, contracts.Conversation, i18n.Language, contracts.Notice) (contracts.MessageID, error) {
	return "", nil
}

func (operatorTalker) WithdrawForOperator(context.Context, contracts.Conversation, contracts.MessageID) error {
	return nil
}

func TestContributedCommandsSurviveDegrading(t *testing.T) {
	sets := []host.Deps{{Gateway: talker{}}}

	gws, _, extra, err := bindGateways(testMessages(), sets, i18n.English)
	if err != nil {
		t.Fatalf("bind: %v", err)
	}

	if _, ok := gws[0].Gateway.(contracts.CommandSource); ok {
		t.Fatal("the wrapped gateway is expected to have lost Commands; this test proves nothing otherwise")
	}
	again, err := host.CollectCommands(gws)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Fatal("collecting after wrapping is expected to yield nothing")
	}

	var got []string
	for _, c := range extra {
		got = append(got, strings.Join(c.Path, " "))
	}
	if len(got) != 1 || got[0] != "fake channel read" {
		t.Fatalf("the plugin's verb must reach the daemon namespaced under its kind, got %v", got)
	}
}

func TestTheOperatorPortSurvivesTheGatewayBinding(t *testing.T) {
	sets := []host.Deps{{Gateway: operatorTalker{}}, {Gateway: talker{}}}
	gws, _, _, err := bindGateways(testMessages(), sets, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range []bool{true, false} {
		if _, got := contracts.OperatorPosterOf(gws[index].Gateway); got != want {
			t.Fatalf("gateway %d: OperatorPosterOf after binding = %v, want %v", index, got, want)
		}
	}
}

func mustCmd(cmd contracts.Cmd, err error) contracts.Cmd {
	if err != nil {
		panic(err)
	}
	return cmd
}

func mustCmds(cmds []contracts.Cmd, err error) []contracts.Cmd {
	if err != nil {
		panic(err)
	}
	return cmds
}
