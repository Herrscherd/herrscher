package hosted

import (
	"errors"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestOnlyTheConnectorsWithAFreeFamilyAreAccepted(t *testing.T) {
	declared := make([]*connector.Connector, 0, 4)
	for _, family := range []string{"alpha", "help", "alpha", "beta"} {
		declared = append(declared, connectorstest.New(t, family).Connector())
	}
	var refused []error
	accepted := Accept(declared, Ground{Dir: t.TempDir(), Reserved: []string{"help"}}, func(family string, err error) {
		refused = append(refused, err)
		if want := []string{"help", "alpha"}[len(refused)-1]; family != want {
			t.Errorf("refusal %d names %q, want %q", len(refused), family, want)
		}
	})
	names := make([]string, 0, len(accepted))
	for _, conn := range accepted {
		names = append(names, conn.Family())
	}
	if want := []string{"alpha", "beta"}; !slices.Equal(names, want) {
		t.Fatalf("accepted %v, want %v", names, want)
	}
	if len(refused) != 2 || !errors.Is(refused[0], connector.ErrReservedFamily) || !errors.Is(refused[1], connector.ErrFamilyTaken) {
		t.Fatalf("refused %v, want the reserved word then the taken family", refused)
	}
}

func TestEveryKnownRefusalHasATextInBothLanguages(t *testing.T) {
	oracle := map[error]clitext.Key{
		connector.ErrMissingResource:      clitext.HostWarnRefusedConnector,
		contracts.ErrInvalidConnectorWord: clitext.HostWarnConnectorWord,
		connector.ErrReservedFamily:       clitext.HostWarnConnectorReserved,
		connector.ErrFamilyTaken:          clitext.HostWarnConnectorTaken,
		connectors.ErrFamilyFile:          clitext.HostWarnConnectorFile,
		connectors.ErrFamilyDir:           clitext.HostWarnConnectorDir,
	}
	if len(refusals()) != len(oracle) {
		t.Fatalf("the refusal table has %d causes, the test knows %d: a new cause needs its own key and a line here", len(refusals()), len(oracle))
	}
	oracle[errors.New("the declaration has no operation")] = clitext.HostWarnConnectorDeclared
	for cause, want := range oracle {
		if got := RefusalKey(cause); got != want {
			t.Errorf("the cause %q has key %q, want %q", cause, got, want)
		}
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			if text, err := clitext.NewMessages().Text(lang, want, clitext.Params{clitext.ParamFamily: testFamily}); err != nil || text == "" {
				t.Errorf("the key %q has no text in %v: %v", want, lang, err)
			}
		}
	}
}
