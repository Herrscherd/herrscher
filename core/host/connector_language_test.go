//go:build !windows

package host

import (
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestAFamilyAnswersInTheCallersLanguage(t *testing.T) {
	fake := connectorstest.New(t, "alpha")
	partDir := t.TempDir()
	verbs := newConnectorVerbs(newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, partDir, &noticeSlot{}, fake.Connector())
	french := clitext.WithCallerLanguage(withLocalPrincipal(t.Context()), "fr")
	empty, err := verbs.list(french, contracts.Input{})
	if out := resultText(t, empty, err); !strings.HasPrefix(out, "Aucun alpha") {
		t.Fatalf("alpha list for a French caller = %q, want French", out)
	}
	if addErr := connectorService(partDir, nil, fake.Connector()).Catalog().Add(t.Context(), connectors.Instance{Name: "gdrive", Kind: connectorstest.KindLinked}, nil, ""); addErr != nil {
		t.Fatal(addErr)
	}
	fake.Put(t, "gdrive", "a.md", "x")
	read, _ := verbs.connector().Operation("read")
	copied, err := verbs.runOperation(french, read, contracts.Input{Args: map[string]string{"to": filepath.Join(t.TempDir(), "a.md")}, Rest: []string{"gdrive", "a.md"}})
	if out := resultText(t, copied, err); !strings.Contains(out, "copiés dans") {
		t.Fatalf("alpha read --to for a French caller = %q, want French", out)
	}
}
