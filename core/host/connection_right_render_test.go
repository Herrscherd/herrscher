package host

import (
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestConnectionRightRefusalCarriesItsFrenchReasonThroughRender(t *testing.T) {
	messages := clitext.NewMessages()
	localized := localizedConnectionRight(messages, i18n.French, connectionRightError{sentinel: errConnectionRight})
	rendered := cli.Localize(messages, localized, i18n.French)
	if want := connectionRightCatalogText(t, messages, i18n.French); !strings.Contains(rendered.Error(), want) {
		t.Fatalf("fr render = %q, want it to carry the catalog text of cli.host.fault.connection_right %q", rendered, want)
	}
}

func TestRemoteConnectionRightRefusalReachesTheClientInFrench(t *testing.T) {
	messages := clitext.NewMessages()
	refused := localizedConnectionRight(messages, i18n.French, connectionRightError{sentinel: errConnectionRight})
	msg := refused.Error()
	resp := cmdResponse{Err: &msg, Notice: encodedNotice(refused)}
	rendered := cli.Localize(messages, commandFailure(resp), i18n.French)
	if want := connectionRightCatalogText(t, messages, i18n.French); !strings.Contains(rendered.Error(), want) {
		t.Fatalf("client fr render = %q, want it to carry the catalog text %q", rendered, want)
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

func connectionRightCatalogText(t *testing.T, messages *clitext.Messages, lang i18n.Language) string {
	t.Helper()
	text, err := messages.Text(lang, clitext.HostFaultConnectionRight, nil)
	if err != nil {
		t.Fatal(err)
	}
	return text
}
