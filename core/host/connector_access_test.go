package host

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestEveryConnectorOperationCommandCarriesTheAccessItDeclares(t *testing.T) {
	connector := connectorstest.New(t, "drive").Connector()
	verbs := newConnectorVerbs(newHostMessages(), clitext.NewMessages(), func() i18n.Language { return i18n.English }, state.NewState(t.TempDir()+"/state.json"), t.TempDir(), nil, connector)
	operations := connector.Operations()
	if len(operations) == 0 {
		t.Fatal("the fake connector declares no operation")
	}
	for _, spec := range operations {
		want := spec.Access()
		if !want.Valid() {
			t.Fatalf("operation %q declares access %+v, want a resource and a level", spec.Name, want)
		}
		if got := verbs.operationCommand(spec).Access; got != want {
			t.Errorf("operation %q command access = %+v, want %+v from its declaration", spec.Name, got, want)
		}
	}
}
