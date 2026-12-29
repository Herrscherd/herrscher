package host

import (
	"io/fs"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/commandregistry"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
)

func TestARegisteredConnectorFamilyTakesItsKeysFromItsCatalog(t *testing.T) {
	messages, err := clitext.MessagesWithCatalogs(map[string]fs.FS{deskFamily: deskCatalog()})
	if err != nil {
		t.Fatal(err)
	}
	reg := commandregistry.New(messages)
	carried := mountConnectors(reg, nil, connectionview.Services(t.TempDir(), nil, []*connector.Connector{deskOperations(&memoryRemote{})}))
	if !carried.commands.Has(deskFamily) {
		t.Fatal("the connector family was refused at registration")
	}
	texts, err := clitext.LoadHostTexts()
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Index().Check(texts); err != nil {
		t.Errorf("Check refuses a registered connector family whose keys live in its catalog: %v", err)
	}
}
