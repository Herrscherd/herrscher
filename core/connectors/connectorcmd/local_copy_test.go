//go:build !windows

package connectorcmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestAFileCopyNeedsASessionOrTheOperatorsTerminal(t *testing.T) {
	fake := connectorstest.New(t, "alpha")
	commands := commandsOf(t, i18n.English, fake.Connector())
	if err := commands.needs.Service.Catalog().Add(t.Context(), connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked}, nil, ""); err != nil {
		t.Fatal(err)
	}
	fake.Put(t, "bravo", "a.md", "x")
	read, _ := commands.connector().Operation("read")
	dest := filepath.Join(t.TempDir(), "copy")
	input := command.Input{Args: map[string]string{"to": dest}, Rest: []string{"bravo", "a.md"}}
	for name, ctx := range map[string]context.Context{"no principal": t.Context(), "a gateway human": contracts.WithPrincipal(t.Context(), "chat:42")} {
		if _, err := commands.runOperation(ctx, read, input); !errors.Is(err, errLocalForbidden) {
			t.Errorf("%s: err = %v, want errLocalForbidden", name, err)
		}
	}
	if _, err := commands.runOperation(operatorContext(t), read, input); err != nil {
		t.Fatalf("the operator's terminal: %v", err)
	}
	if raw, err := os.ReadFile(dest); err != nil || string(raw) != "x" {
		t.Fatalf("copy = %q, %v", raw, err)
	}
}
