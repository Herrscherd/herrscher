package host

import (
	"io/fs"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestARegisteredConnectorFamilyTakesItsKeysFromItsCatalog(t *testing.T) {
	hosted := newConnectorHost(newHostMessages(), clitext.NewMessages(), func() i18n.Language { return i18n.English }, state.NewState(t.TempDir()+"/state.json"), t.TempDir(), nil, []*contracts.Connector{deskOperations(&memoryRemote{})})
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
	if err := reg.Index().Check(nil, texts); err != nil {
		t.Errorf("Check refuses a registered connector family whose keys live in its catalog: %v", err)
	}
}
