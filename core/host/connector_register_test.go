package host

import (
	"io/fs"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestARegisteredConnectorFamilyTakesItsKeysFromItsCatalog(t *testing.T) {
	hosted := newConnectorHost(clitext.NewMessages(), testLanguage(), nil, nil, connectorServices(t.TempDir(), nil, []*contracts.Connector{deskOperations(&memoryRemote{})}))
	messages, err := clitext.MessagesWithCatalogs(map[string]fs.FS{deskFamily: deskCatalog()})
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(messages)
	addListHelp(reg)
	hosted.register(reg)
	if hosted.families[deskFamily] == nil {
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
