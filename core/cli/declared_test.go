package cli

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestDeclaredKeepsARefusedDeclaration(t *testing.T) {
	var verbs Declared
	verbs.Add(contracts.Cmd{Path: []string{"alpha", "beta"}}, contracts.ErrParam)
	verbs.Add(contracts.Cmd{Path: []string{"alpha", "gamma"}}, nil)
	if _, err := verbs.Result(); !errors.Is(err, contracts.ErrParam) {
		t.Fatalf("Result() error = %v, want contracts.ErrParam", err)
	}
	if err := verbs.AddTo(NewRegistry(clitext.NewMessages())); !errors.Is(err, contracts.ErrParam) {
		t.Fatalf("AddTo() error = %v, want contracts.ErrParam", err)
	}
}
