package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type fakeGateway struct{}

func (fakeGateway) Manifest() contracts.Manifest { return contracts.Manifest{} }
func (fakeGateway) Post(context.Context, contracts.Conversation, string) (contracts.MessageID, error) {
	return "", nil
}

func (fakeGateway) Reply(context.Context, contracts.Conversation, contracts.MessageID, string) (contracts.MessageID, error) {
	return "", nil
}

func (fakeGateway) React(context.Context, contracts.Conversation, contracts.MessageID, string) error {
	return nil
}

func (fakeGateway) Menu(context.Context, contracts.Conversation, contracts.MessageID, string, []contracts.Choice) error {
	return nil
}

type declaredVerbsGateway struct {
	fakeGateway

	kind string
	cmds []contracts.Command
}

func (g declaredVerbsGateway) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: g.kind, Category: contracts.CategoryGateway}
}

func (g declaredVerbsGateway) Commands() ([]contracts.Command, error) {
	return g.cmds, nil
}

func keyedRun(context.Context, contracts.Input) (contracts.Result, error) {
	return contracts.DataResult("ran"), nil
}
