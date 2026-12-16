package declare

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func noop(context.Context, contracts.Input) (contracts.Result, error) {
	return contracts.Result{}, nil
}

func TestCmdReturnsTheDeclaredCommand(t *testing.T) {
	cmd := Cmd(contracts.New("session", "create").Param("name", "key", true).Do(noop))
	if len(cmd.Path) != 2 || cmd.Path[0] != "session" || cmd.Path[1] != "create" {
		t.Fatalf("path = %v, want [session create]", cmd.Path)
	}
	if len(cmd.Params) != 1 || cmd.Params[0].Name != "name" {
		t.Fatalf("params = %v, want the name parameter", cmd.Params)
	}
}

func TestCmdPanicsOnRefusedDeclaration(t *testing.T) {
	defer func() {
		recovered := recover()
		err, ok := recovered.(error)
		if !ok || !errors.Is(err, contracts.ErrParam) {
			t.Fatalf("recovered %v, want an error wrapping contracts.ErrParam", recovered)
		}
	}()
	Cmd(contracts.New("session", "create").Secret().Do(noop))
	t.Fatal("Cmd did not panic on a refused declaration")
}
