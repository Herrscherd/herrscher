package host

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

func TestConnectionRightRefusalCarriesItsFrenchReasonThroughRender(t *testing.T) {
	messages := clitext.NewMessages()
	localized := localizedConnectionRight(messages, i18n.French, connectionRightError{sentinel: errConnectionRight})
	rendered := cli.Localize(messages, localized, i18n.French)
	if want := connectionRightCatalogText(t, messages, i18n.French); !strings.Contains(rendered.Error(), want) {
		t.Fatalf("fr render = %q, want it to carry the catalog text of cli.host.fault.connection_right %q", rendered, want)
	}
}

func TestRemoteConnectionRightRefusalReachesTheClientInTheCallerLanguage(t *testing.T) {
	for _, tc := range []struct {
		tag  string
		lang i18n.Language
	}{
		{tag: "fr", lang: i18n.French},
		{tag: "en", lang: i18n.English},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			store := shareTestStore(t, shareTestConnection)
			linkedGateway(t, store, "operator")
			h := connectionRightHub(t, store)
			ctx := clitext.WithCallerLanguage(contracts.WithPrincipal(context.Background(), linkedChatIdentity), tc.tag)
			_, err := h.Dispatch(ctx, []string{"connection", "share", shareTestConnection, "ana"})
			want := connectionRightCatalogText(t, clitext.NewMessages(), tc.lang)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("client %s refusal = %v, want it to carry the catalog text %q", tc.tag, err, want)
			}
			requireAccessRefusedNotice(t, err)
		})
	}
}

func TestConnectionRightRefusalStillCarriesAccessRefusedForTheContract(t *testing.T) {
	localized := localizedConnectionRight(clitext.NewMessages(), i18n.French, connectionRightError{sentinel: errConnectionRight})
	noticed, ok := errors.AsType[contracts.NoticeError](localized)
	if !ok {
		t.Fatalf("localized refusal = %v, want the contract notice still reachable", localized)
	}
	if got := noticed.Notice().Code; got != contracts.CodeAccessRefused {
		t.Fatalf("notice code = %v, want CodeAccessRefused", got)
	}
}

func TestConnectionRightRefusalKeepsAccessRefusedWhenTheTextFails(t *testing.T) {
	failing := func(clitext.Key) (string, error) { return "", errors.New("no catalog") }
	localized := refuseConnectionRight(connectionRightError{sentinel: errConnectionRight}, failing)
	noticed, ok := errors.AsType[contracts.NoticeError](localized)
	if !ok {
		t.Fatalf("refusal = %v, want the contract notice still reachable", localized)
	}
	if got := noticed.Notice().Code; got != contracts.CodeAccessRefused {
		t.Fatalf("notice code = %v, want CodeAccessRefused", got)
	}
	if localized.Error() != errConnectionRight.Error() {
		t.Fatalf("refusal = %q, want the english text %q", localized, errConnectionRight)
	}
	if !errors.Is(localized, errConnectionRight) {
		t.Fatal("the refusal lost its sentinel")
	}
}

func connectionRightHub(t *testing.T, store *state.State) *hub {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	relay := shareTestRelay(t, shareTestConnection)
	if err := addConnectionCommands(reg, newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), store, connectionTestCatalog(t, ""), relay, nil); err != nil {
		t.Fatal(err)
	}
	return testHub(t, &hub{messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, st: store, reg: reg, live: make(map[string]liveSession)})
}

func connectionRightCatalogText(t *testing.T, messages *clitext.Messages, lang i18n.Language) string {
	t.Helper()
	text, err := messages.Text(lang, clitext.HostFaultConnectionRight, nil)
	if err != nil {
		t.Fatal(err)
	}
	return text
}
