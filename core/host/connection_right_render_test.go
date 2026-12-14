package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestConnectionRightRefusalKeepsItsFrenchTextThroughRender(t *testing.T) {
	messages := clitext.NewMessages()
	localized := localizeHostError(newHostMessages(), messages, i18n.French, connectionRightError{sentinel: errConnectionRight})
	_, rendered := cli.Render(messages, contracts.Result{}, localized, i18n.French)
	if rendered == nil {
		t.Fatal("render returned no error text")
	}
	if got, want := rendered.Error(), connectionRightCatalogText(t, messages, i18n.French); got != want {
		t.Fatalf("fr render = %q, want the catalog text of cli.host.fault.connection_right %q", got, want)
	}
}

func TestConnectionRightRefusalStillCarriesAccessRefusedForTheContract(t *testing.T) {
	localized := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, connectionRightError{sentinel: errConnectionRight})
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
