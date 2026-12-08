//go:build !windows

package host

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type failingPrivateGateway struct {
	operatorGateway

	id  contracts.MessageID
	err error
}

func (g *failingPrivateGateway) PostForOperator(context.Context, contracts.Conversation, string) (contracts.MessageID, error) {
	return g.id, g.err
}

func TestAnIdentifierReturnedWithAnErrorIsNeverAcknowledged(t *testing.T) {
	driver := &sessionDriver{name: "alpha", noticeLog: slog.New(slog.DiscardHandler)}
	gateway := &failingPrivateGateway{id: "message-1", err: errors.New("the gateway refused the post")}
	targets := []operatorTarget{{poster: gateway, conv: contracts.Conversation{Gateway: "chat", ID: "room"}}}
	if _, landed := driver.postForOperator(t.Context(), "link", targets); landed {
		t.Fatal("postForOperator reported a landed post for an identifier returned with an error, want none")
	}
}

func TestAnIdentifierReturnedWithAnErrorIsWithdrawnOnAbandon(t *testing.T) {
	driver := &sessionDriver{name: "alpha", noticeLog: slog.New(slog.DiscardHandler)}
	gateway := &failingPrivateGateway{id: "message-1", err: errors.New("the gateway refused the post")}
	targets := []operatorTarget{{poster: gateway, conv: contracts.Conversation{Gateway: "chat", ID: "room"}}}
	posts, _ := driver.postForOperator(t.Context(), "link", targets)
	driver.withdrawForOperator(t.Context(), posts)
	if !slices.Contains(gateway.withdrawn, "message-1") {
		t.Fatalf("withdrawn %v, want message-1 withdrawn on abandon", gateway.withdrawn)
	}
}

func TestAnIdentifierReturnedWithAnErrorIsWithdrawnAtRestart(t *testing.T) {
	driver := &sessionDriver{name: "alpha", noticeLog: slog.New(slog.DiscardHandler)}
	gateway := &failingPrivateGateway{id: "message-1", err: errors.New("the gateway refused the post")}
	targets := []operatorTarget{{poster: gateway, conv: contracts.Conversation{Gateway: "chat", ID: "room"}}}
	ledger := newOperatorPostLedger(t.TempDir())
	reserved, err := ledger.reserve(pendingRecordsOf(targets))
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	posts, _ := driver.postForOperator(t.Context(), "link", targets)
	if err := ledger.settle(reserved, posts); err != nil {
		t.Fatalf("settle: %v", err)
	}
	if err := ledger.withdrawLeft(t.Context(), []Deps{{Gateway: gateway}}); err != nil {
		t.Fatalf("withdrawLeft: %v", err)
	}
	if !slices.Contains(gateway.withdrawn, "message-1") {
		t.Fatalf("withdrawn %v after the restart, want message-1 withdrawn", gateway.withdrawn)
	}
}
