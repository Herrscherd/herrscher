//go:build !windows

package connectorcmd

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestAFamilyAnswersInTheCallersLanguage(t *testing.T) {
	fake := connectorstest.New(t, "alpha")
	commands := commandsOf(t, i18n.English, fake.Connector())
	french := clitext.WithCallerLanguage(operatorContext(t), "fr")
	empty, err := commands.list(french, command.Input{})
	if out := rendered(t, empty, err); !strings.HasPrefix(out, "Aucun alpha") {
		t.Fatalf("alpha list for a French caller = %q, want French", out)
	}
	if addErr := commands.needs.Service.Catalog().Add(t.Context(), connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked}, nil, ""); addErr != nil {
		t.Fatal(addErr)
	}
	fake.Put(t, "bravo", "a.md", "x")
	read, _ := commands.connector().Operation("read")
	copied, err := commands.runOperation(french, read, command.Input{Args: map[string]string{"to": filepath.Join(t.TempDir(), "a.md")}, Rest: []string{"bravo", "a.md"}})
	if out := rendered(t, copied, err); !strings.Contains(out, "copiés dans") {
		t.Fatalf("alpha read --to for a French caller = %q, want French", out)
	}
}
