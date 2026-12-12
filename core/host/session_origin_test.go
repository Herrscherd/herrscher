package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestOnlyTheOperatorNamesTheGatewayOfAMessage(t *testing.T) {
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	withOrigin := contracts.Input{Args: map[string]string{paramName: "alpha", "text": "hi", "origin": "gateway-a"}}

	if err := sendToSession(withSessionPrincipal(t.Context(), "alpha"), sessions, withOrigin); !errors.Is(err, errSessionOriginForged) {
		t.Fatalf("a session naming the gateway of a message: error = %v, want errSessionOriginForged", err)
	}
	if _, reached := errors.AsType[*NotFoundError](sendToSession(withLocalPrincipal(t.Context()), sessions, withOrigin)); !reached {
		t.Fatal("the operator naming the gateway must reach the session table")
	}
}
