package main

import (
	"context"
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

func (talker) Commands() ([]contracts.Command, error) {
	read, err := contracts.ParseName("read")
	if err != nil {
		return nil, err
	}
	return []contracts.Command{contracts.Leaf(read, contracts.EffectRead, func(context.Context, contracts.Input) (contracts.Result, error) {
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

	gws, _, extra, err := bindGateways(sets, i18n.English)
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

	if len(extra) != 1 || extra[0].Kind != "fake" {
		t.Fatalf("the plugin's family must reach the daemon named by its kind, got %v", extra)
	}
}

func TestTheOperatorPortSurvivesTheGatewayBinding(t *testing.T) {
	sets := []host.Deps{{Gateway: operatorTalker{}}, {Gateway: talker{}}}
	gws, _, _, err := bindGateways(sets, i18n.English)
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
