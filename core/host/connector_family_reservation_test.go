package host

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/plugincmd"
)

func TestARefusedMemoryVerbDoesNotReserveTheFamilyOfAHealthyConnector(t *testing.T) {
	healthy := connectorstest.New(t, "alpha").Connector()
	keyed := command.Leaf(mustName(t, "keyed"), contracts.EffectRead, keyedRun).Access(contracts.ResourceConnection)
	declared := memoryPluginOf(command.Family(mustName(t, "alpha"), contracts.RoleOperator, keyed))
	var warnings bytes.Buffer
	reg, deps, err := buildRegistryWithConnectors(t, &warnings, []*connector.Connector{healthy}, []plugin.Plugin{declared}, plugincmd.Collected{})
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	if !slices.Contains(deps.connectors.families.Names(), "alpha") {
		t.Fatalf("the healthy connector alpha was left out because a refused memory verb reserved its family: %q", warnings.String())
	}
	if !mountedFamilies(reg)["alpha"] {
		t.Fatal("the family of the healthy connector alpha is not registered")
	}
	if strings.Contains(warnings.String(), "was left out") {
		t.Fatalf("the healthy connector was reported as refused: %q", warnings.String())
	}
	if !strings.Contains(warnings.String(), "plugin kind memory-plugin reuses a core command family, so it is refused") {
		t.Fatalf("the refused memory verb has no notice: %q", warnings.String())
	}
}

func TestAGatewayCommandInAConnectorFamilyIsSetAsideAndTheConnectorStaysHosted(t *testing.T) {
	healthy := connectorstest.New(t, "alpha").Connector()
	families := gatewayFamiliesOf(t, "alpha", command.Leaf(mustName(t, "keyed"), contracts.EffectRead, keyedRun).Access(contracts.ResourceConnection))
	var warnings bytes.Buffer
	reg, deps, err := buildRegistryWithConnectors(t, &warnings, []*connector.Connector{healthy}, nil, families)
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	if !slices.Contains(deps.connectors.families.Names(), "alpha") {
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
	families := gatewayFamiliesOf(
		t, "alpha",
		command.Leaf(mustName(t, "keyed"), contracts.EffectRead, keyedRun).Access(contracts.ResourceConnection),
		command.Leaf(mustName(t, "other"), contracts.EffectRead, keyedRun).Access(contracts.ResourceConnection),
	)
	var warnings bytes.Buffer
	reg, deps, err := buildRegistryWithConnectors(t, &warnings, []*connector.Connector{healthy}, nil, families)
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	if !slices.Contains(deps.connectors.families.Names(), "alpha") {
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

func gatewayFamiliesOf(t *testing.T, kind string, leaves ...command.Command) plugincmd.Collected {
	t.Helper()
	collected := plugincmd.Collect([]plugin.GatewaySet{{Gateway: declaredVerbsGateway{kind: kind, cmds: leaves}}})
	if len(collected.Refused) != 0 {
		t.Fatalf("the commands of %s were refused: %v", kind, collected.Refused)
	}
	return collected
}

func TestEachKnownConnectorRefusalIsNoticedWithItsOwnTextInBothLanguages(t *testing.T) {
	oracle := []struct {
		cause error
		key   clitext.Key
	}{
		{connector.ErrMissingResource, clitext.HostWarnRefusedConnector},
		{contracts.ErrInvalidConnectorWord, clitext.HostWarnConnectorWord},
		{connector.ErrReservedFamily, clitext.HostWarnConnectorReserved},
		{connector.ErrFamilyTaken, clitext.HostWarnConnectorTaken},
		{connectors.ErrFamilyFile, clitext.HostWarnConnectorFile},
		{connectors.ErrFamilyDir, clitext.HostWarnConnectorDir},
	}
	for _, want := range oracle {
		if got := hosted.RefusalKey(want.cause); got != want.key {
			t.Fatalf("the cause %q is noticed with key %q, want %q", want.cause, got, want.key)
		}
		assertNoticeIsKeyText(t, want.cause, want.key, i18n.English)
		assertNoticeIsKeyText(t, want.cause, want.key, i18n.French)
	}
}

func TestAnUnlistedConnectorRefusalGetsTheGenericNotice(t *testing.T) {
	cause := errors.New("the declaration has no operation")
	if got := hosted.RefusalKey(cause); got != clitext.HostWarnConnectorDeclared {
		t.Fatalf("an unlisted cause is noticed with key %q, want the generic %q", got, clitext.HostWarnConnectorDeclared)
	}
	assertNoticeIsKeyText(t, cause, clitext.HostWarnConnectorDeclared, i18n.French)
}

func assertNoticeIsKeyText(t *testing.T, cause error, key clitext.Key, lang i18n.Language) {
	t.Helper()
	var out bytes.Buffer
	warn := warnRefusedConnector(&out, clitext.NewMessages(), func() i18n.Language { return lang })
	warn("alpha", cause)
	expected, err := clitext.NewMessages().Text(lang, key, clitext.Params{clitext.ParamFamily: "alpha"})
	if err != nil {
		t.Fatalf("the key %q has no text in %v: %v", key, lang, err)
	}
	if out.String() != expected+"\n" {
		t.Fatalf("the notice for %q in %v is %q, want the text of %q: %q", cause, lang, out.String(), key, expected)
	}
	if lang == i18n.French && strings.Contains(out.String(), cause.Error()) {
		t.Fatalf("the French notice for %q carries the English reason: %q", cause, out.String())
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
		options := Options{Connectors: []*connector.Connector{connectorstest.New(t, "help").Connector()}, Warnings: &warn, Language: tc.lang, DefaultLanguage: tc.lang}
		if accepted := options.acceptedConnectors(clitext.NewMessages()); len(accepted) != 0 {
			t.Fatalf("the connector in a reserved family was hosted in %v: %d", tc.lang, len(accepted))
		}
		if !strings.Contains(warn.String(), tc.want) {
			t.Fatalf("no notice naming the connector in %v: %q", tc.lang, warn.String())
		}
		if strings.Contains(warn.String(), "{{") {
			t.Fatalf("the notice in %v was not rendered: %q", tc.lang, warn.String())
		}
	}
}

func TestTheLocalRegistryMountsEveryVerbOfAHostedConnector(t *testing.T) {
	healthy := connectorstest.New(t, "alpha").Connector()
	var warnings bytes.Buffer
	reg, _, err := buildRegistryWithConnectors(t, &warnings, []*connector.Connector{healthy}, nil, plugincmd.Collected{})
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	var mounted int
	for _, verb := range reg.Index().Verbs() {
		if verb.Path[0] != "alpha" {
			continue
		}
		mounted++
		if _, ok := reg.Index().Mounted(verb.Path); !ok {
			t.Fatalf("the local registry leaves the connector verb %q unmounted", strings.Join(verb.Path, " "))
		}
	}
	if mounted == 0 {
		t.Fatal("the hosted connector alpha exposes no verb on the local registry")
	}
}

func TestEveryNativeFamilyIsReservedFromConnectors(t *testing.T) {
	h := lifecycleHub(t, authzState(t, nil, nil), testApprovals(t))
	reserved := connectorcmd.ReservedFamilies()
	verbs := h.reg.Index().Verbs()
	if len(verbs) == 0 {
		t.Fatal("the daemon mounts no verb")
	}
	for index := range verbs {
		if path := verbs[index].Path; !slices.Contains(reserved, path[0]) {
			t.Errorf("a connector could take the native family of %v", path)
		}
	}
}
