package connectorcmd

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/connectors"
)

func TestTheOperatorCommandKeepsTheDefault(t *testing.T) {
	name, err := contracts.ParseConnectorName("box")
	if err != nil {
		t.Fatal(err)
	}
	request := connectors.AddRequest{Name: name, Kind: connector.Kind{Name: "oauth"}, Access: connectors.AccessRead, Default: true}
	if got, want := TerminalAdd("drive", request), "herrscher drive add box --kind oauth --agents read --default"; got != want {
		t.Fatalf("operator command = %q, want %q: the operator must see the default the session asked for", got, want)
	}
	request.Default = false
	if got, want := TerminalAdd("drive", request), "herrscher drive add box --kind oauth --agents read"; got != want {
		t.Fatalf("operator command = %q, want %q without the default", got, want)
	}
}
