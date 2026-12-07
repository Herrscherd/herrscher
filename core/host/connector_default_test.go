package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors"
)

func TestTheOperatorCommandKeepsTheDefault(t *testing.T) {
	name, err := contracts.ParseConnectorName("box")
	if err != nil {
		t.Fatal(err)
	}
	request := addRequest{name: name, kind: contracts.ConnectorKind{Name: "oauth"}, access: connectors.AccessRead, makeDefault: true}
	if got, want := request.operatorCommand("drive"), "herrscher drive add box --kind oauth --agents read --default"; got != want {
		t.Fatalf("operator command = %q, want %q: the operator must see the default the session asked for", got, want)
	}
	request.makeDefault = false
	if got, want := request.operatorCommand("drive"), "herrscher drive add box --kind oauth --agents read"; got != want {
		t.Fatalf("operator command = %q, want %q without the default", got, want)
	}
}
