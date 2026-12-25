//go:build !windows

package host

import (
	"errors"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
)

func operatorTableIn(t *testing.T, window approval.QuietHours, gateway contracts.Gateway) *sessionTable {
	t.Helper()
	driver := newSessionDriver(clitext.NewMessages(), "alpha", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
	driver.quiet = quietAtNoon(t, window)
	return &sessionTable{m: map[string]*sessionDriver{"alpha": driver}}
}

func TestQuietWindowKeepsConnectorNoticesFromReachingTheOperator(t *testing.T) {
	gateway := &namedOperatorGateway{kind: "chat"}
	table := operatorTableIn(t, windowAroundNoon(), gateway)

	if _, _, err := table.postToOperator(t.Context(), "alpha", contracts.Notice{Code: contracts.CodeConnectorNotice}, operatorpost.Wait{}, operatorLedgerIn(t.TempDir())); !errors.Is(err, quiet.ErrHeld) {
		t.Fatalf("the held connector notice reports %v, want the quiet-window hold", err)
	}

	if private, _ := gateway.operatorPosts(); len(private) != 0 {
		t.Fatalf("the operator received %d connector notices during the quiet window: %v", len(private), private)
	}
}

func TestOutsideTheQuietWindowConnectorNoticesReachTheOperator(t *testing.T) {
	gateway := &namedOperatorGateway{kind: "chat"}
	table := operatorTableIn(t, windowAfterNoon(), gateway)

	_, landed, err := table.postToOperator(t.Context(), "alpha", contracts.Notice{Code: contracts.CodeConnectorNotice}, operatorpost.Wait{}, operatorLedgerIn(t.TempDir()))
	if err != nil || !landed {
		t.Fatalf("the connector notice landed %v with %v outside the quiet window, want it posted", landed, err)
	}
	if private, _ := gateway.operatorPosts(); len(private) != 1 {
		t.Fatalf("the operator received %d connector notices outside the quiet window, want 1", len(private))
	}
}
