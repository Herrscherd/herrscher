package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func sendWithOrigin(origin string) contracts.Input {
	return contracts.Input{Args: map[string]string{paramName: "alpha", "text": "hi", "origin": origin}}
}

func TestOnlyTheOperatorNamesTheGatewayOfAMessage(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	sessions.gateways = []Deps{kindedDep("gateway-a")}

	if err := sendToSession(authz.WithPrincipal(t.Context(), authz.SessionPrincipal("alpha")), sessions, sendWithOrigin("gateway-a")); !errors.Is(err, errSessionOriginForged) {
		t.Fatalf("a session naming the gateway of a message: error = %v, want errSessionOriginForged", err)
	}
	if _, reached := errors.AsType[*NotFoundError](sendToSession(WithLocalOperator(t.Context()), sessions, sendWithOrigin("gateway-a"))); !reached {
		t.Fatal("the operator naming the gateway must reach the session table")
	}
}

func TestTheOriginOfAMessageIsTheTerminalOrARunningGateway(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	sessions.gateways = []Deps{kindedDep("gateway-a"), {}}
	operator := WithLocalOperator(t.Context())

	for _, known := range []string{"terminal", "gateway-a"} {
		if _, reached := errors.AsType[*NotFoundError](sendToSession(operator, sessions, sendWithOrigin(known))); !reached {
			t.Fatalf("origin %q must reach the session table", known)
		}
	}
	for _, unknown := range []string{"gateway-b", "Gateway-A", "gateway-a "} {
		if err := sendToSession(operator, sessions, sendWithOrigin(unknown)); !errors.Is(err, errSessionOriginUnknown) {
			t.Fatalf("origin %q: error = %v, want errSessionOriginUnknown", unknown, err)
		}
	}
}
