package main

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/plugincmd"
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

func (talker) Commands() ([]command.Command, error) {
	read, err := command.ParseName("read")
	if err != nil {
		return nil, err
	}
	return []command.Command{command.Leaf(read, contracts.EffectRead, func(context.Context, command.Input) (contracts.Result, error) {
		return contracts.DataResult("ok"), nil
	})}, nil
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

	gws, _, commands := bindGateways(sets)
	if len(commands.Refused) != 0 {
		t.Fatalf("bind: %v", commands.Refused)
	}

	if _, ok := gws[0].Gateway.(plugin.CommandSource); ok {
		t.Fatal("the wrapped gateway is expected to have lost Commands; this test proves nothing otherwise")
	}
	if again := plugincmd.Collect(gws); len(again.Families) != 0 || len(again.Refused) != 0 {
		t.Fatal("collecting after wrapping is expected to yield nothing")
	}

	if len(commands.Families) != 1 || commands.Families[0].Kind != "fake" {
		t.Fatalf("the plugin's family must reach the daemon named by its kind, got %v", commands.Families)
	}
}

func TestTheOperatorPortSurvivesTheGatewayBinding(t *testing.T) {
	sets := []host.Deps{{Gateway: operatorTalker{}}, {Gateway: talker{}}}
	gws, _, commands := bindGateways(sets)
	if len(commands.Refused) != 0 {
		t.Fatal(commands.Refused)
	}
	for index, want := range []bool{true, false} {
		if _, got := gateway.OperatorPosterOf(gws[index].Gateway); got != want {
			t.Fatalf("gateway %d: OperatorPosterOf after binding = %v, want %v", index, got, want)
		}
	}
}
