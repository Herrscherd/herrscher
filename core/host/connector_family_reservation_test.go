package host

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestARefusedMemoryVerbDoesNotReserveTheFamilyOfAHealthyConnector(t *testing.T) {
	keyed := neutralMemoryVerbAt([]string{"alpha", "keyed", "--key"}, neutralKeyedReadAccess())
	healthy := connectorstest.New(t, "alpha").Connector()
	var warnings bytes.Buffer
	reg, deps, err := buildRegistryWithConnectors(t, i18n.English, &warnings, []*contracts.Connector{healthy}, []contracts.MemoryVerb{keyed}, nil)
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	if !slices.Contains(deps.connectors.familyNames(), "alpha") {
		t.Fatalf("the healthy connector alpha was left out because a refused memory verb reserved its family: %q", warnings.String())
	}
	if !reg.Families()["alpha"] {
		t.Fatal("the family of the healthy connector alpha is not registered")
	}
	if strings.Contains(warnings.String(), "was left out") {
		t.Fatalf("the healthy connector was reported as refused: %q", warnings.String())
	}
	if !strings.Contains(warnings.String(), "only admits the memory and skill families") {
		t.Fatalf("the refused memory verb has no notice: %q", warnings.String())
	}
}

func TestAGatewayCommandInAConnectorFamilyIsSetAsideAndTheConnectorStaysHosted(t *testing.T) {
	healthy := connectorstest.New(t, "alpha").Connector()
	gateway := contracts.New("alpha", "keyed").Access(contracts.ResourceFolder, contracts.LevelAdmin).Do(nil)
	var warnings bytes.Buffer
	reg, deps, err := buildRegistryWithConnectors(t, i18n.English, &warnings, []*contracts.Connector{healthy}, nil, []contracts.Cmd{gateway})
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	if !slices.Contains(deps.connectors.familyNames(), "alpha") {
		t.Fatalf("the connector alpha was left out because a gateway command claimed its family: %q", warnings.String())
	}
	if reg.Contributed([]string{"alpha", "keyed"}) {
		t.Fatal("the gateway command in the connector family was admitted over the connector")
	}
	if !strings.Contains(warnings.String(), "plugin kind alpha is the family of a connector, so its commands are set aside and the connector stays hosted") {
		t.Fatalf("the gateway command in the connector family has no notice: %q", warnings.String())
	}
}

func TestGatewayCommandsOfOneConnectorKindAreNoticedOnce(t *testing.T) {
	healthy := connectorstest.New(t, "alpha").Connector()
	keyed := contracts.New("alpha", "keyed").Access(contracts.ResourceFolder, contracts.LevelAdmin).Do(nil)
	other := contracts.New("alpha", "other").Access(contracts.ResourceFolder, contracts.LevelAdmin).Do(nil)
	var warnings bytes.Buffer
	reg, deps, err := buildRegistryWithConnectors(t, i18n.English, &warnings, []*contracts.Connector{healthy}, nil, []contracts.Cmd{keyed, other})
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	if !slices.Contains(deps.connectors.familyNames(), "alpha") {
		t.Fatalf("the connector alpha was left out: %q", warnings.String())
	}
	if reg.Contributed([]string{"alpha", "keyed"}) || reg.Contributed([]string{"alpha", "other"}) {
		t.Fatal("a gateway command in the connector family was admitted over the connector")
	}
	const notice = "plugin kind alpha is the family of a connector"
	if count := strings.Count(warnings.String(), notice); count != 1 {
		t.Fatalf("the connector family notice appears %d times, want once: %q", count, warnings.String())
	}
	if strings.Contains(warnings.String(), "reuses a core command family") {
		t.Fatalf("the connector family is reported as a core command family: %q", warnings.String())
	}
}

func TestAConnectorRefusedInFrenchNamesNoEnglishReason(t *testing.T) {
	causes := []error{
		contracts.ErrInvalidConnectorWord,
		contracts.ErrReservedFamily,
		contracts.ErrFamilyTaken,
		connectors.ErrFamilyFile,
		connectors.ErrFamilyDir,
		errors.New("the declaration has no operation"),
	}
	for _, cause := range causes {
		var out bytes.Buffer
		warn := warnRefusedConnector(&out, clitext.NewMessages(), func() i18n.Language { return i18n.French })
		warn("alpha", cause)
		if !strings.Contains(out.String(), "le connecteur alpha a été écarté : ") {
			t.Fatalf("no French notice for %q: %q", cause, out.String())
		}
		if strings.Contains(out.String(), cause.Error()) {
			t.Fatalf("the French notice carries the English reason %q: %q", cause, out.String())
		}
	}
}

func TestAConnectorRefusedForAReservedFamilyIsWarnedWithItsReasonInBothLanguages(t *testing.T) {
	cases := []struct {
		lang i18n.Language
		want string
	}{
		{i18n.English, "connector help was left out: "},
		{i18n.French, "le connecteur help a été écarté : "},
	}
	for _, tc := range cases {
		var warn bytes.Buffer
		options := Options{Connectors: []*contracts.Connector{connectorstest.New(t, "help").Connector()}, Warnings: &warn, Language: tc.lang, DefaultLanguage: tc.lang}
		if hosted := options.hostedConnectors(nil, clitext.NewMessages()); len(hosted) != 0 {
			t.Fatalf("the connector in a reserved family was hosted in %v: %d", tc.lang, len(hosted))
		}
		if !strings.Contains(warn.String(), tc.want) {
			t.Fatalf("no notice naming the connector in %v: %q", tc.lang, warn.String())
		}
		if strings.Contains(warn.String(), "{{") {
			t.Fatalf("the notice in %v was not rendered: %q", tc.lang, warn.String())
		}
	}
}
