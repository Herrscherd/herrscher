//go:build !windows

package host

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
)

type stalledOperatorGateway struct {
	fakeGateway

	release chan struct{}
}

func (g *stalledOperatorGateway) PostNoticeForOperator(ctx context.Context, _ contracts.Conversation, _ i18n.Language, _ contracts.Notice) (contracts.MessageID, error) {
	select {
	case <-g.release:
	case <-ctx.Done():
	}
	return "", nil
}

func (g *stalledOperatorGateway) WithdrawForOperator(context.Context, contracts.Conversation, contracts.MessageID) error {
	return nil
}

func silentLedger(t *testing.T) *operatorpost.Ledger {
	t.Helper()
	path := ledgerFile(t.TempDir())
	return operatorpost.NewLedger(operatorpost.Needs{Path: path, Aside: path + ".aside", Write: func(string, []byte, os.FileMode) error { return nil }, Log: slog.New(slog.DiscardHandler)})
}

func TestAStalledGatewayDoesNotHoldTheSignInTellOfAnAbandonableWait(t *testing.T) {
	gateway := &stalledNoticeSink{release: make(chan struct{})}
	t.Cleanup(func() { close(gateway.release) })
	driver := testDriver(driverNeeds{name: "alpha", following: followedBy(plugin.GatewaySet{Gateway: gateway})})
	table := tableOf(driver)
	notice := contracts.Notice{Code: contracts.CodeMCPSignInRequired}
	returned := make(chan func(context.Context), 1)

	go func() {
		returned <- operatorSignInNotice{table: table, ledger: silentLedger(t)}.tell(context.Background(), "alpha", notice, turnInterrupted("wait-1"))
	}()

	select {
	case forget := <-returned:
		forget(context.Background())
	case <-time.After(2 * time.Second):
		t.Fatal("the sign-in tell waited for a stalled gateway, the connection path must not be held")
	}
}

func TestAStalledOperatorDoesNotHoldTheSignInPost(t *testing.T) {
	gateway := &stalledOperatorGateway{release: make(chan struct{})}
	t.Cleanup(func() { close(gateway.release) })
	driver := testDriver(driverNeeds{name: "alpha", following: followedBy(plugin.GatewaySet{Gateway: gateway})})
	table := tableOf(driver)
	notice := contracts.Notice{Code: contracts.CodeMCPSignInRequired}
	returned := make(chan func(context.Context) bool, 1)

	go func() {
		returned <- operatorSignInNotice{table: table, ledger: silentLedger(t)}.post(context.Background(), "alpha", notice, turnInterrupted("wait-1"))
	}()

	select {
	case withdraw := <-returned:
		withdraw(context.Background())
	case <-time.After(2 * time.Second):
		t.Fatal("the sign-in post waited for a stalled operator, the connection path must not be held")
	}
}

func TestAStalledOperatorReturnsTheSignInWithdrawWithinItsContext(t *testing.T) {
	gateway := &stalledOperatorGateway{release: make(chan struct{})}
	t.Cleanup(func() { close(gateway.release) })
	driver := testDriver(driverNeeds{name: "alpha", following: followedBy(plugin.GatewaySet{Gateway: gateway})})
	table := tableOf(driver)
	notice := contracts.Notice{Code: contracts.CodeMCPSignInRequired}
	withdraw := operatorSignInNotice{table: table, ledger: silentLedger(t)}.post(context.Background(), "alpha", notice, turnInterrupted("wait-1"))

	withdrawn := make(chan bool, 1)
	go func() {
		withdrawCtx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		withdrawn <- withdraw(withdrawCtx)
	}()

	select {
	case <-withdrawn:
	case <-time.After(time.Second):
		t.Fatal("the sign-in withdraw ignored its context and waited for the stalled operator")
	}
}

func TestAStalledGatewayReturnsTheSignInForgetWithinItsContext(t *testing.T) {
	gateway := &stalledNoticeSink{release: make(chan struct{})}
	t.Cleanup(func() { close(gateway.release) })
	driver := testDriver(driverNeeds{name: "alpha", following: followedBy(plugin.GatewaySet{Gateway: gateway})})
	table := tableOf(driver)
	notice := contracts.Notice{Code: contracts.CodeMCPSignInRequired}
	forget := operatorSignInNotice{table: table, ledger: silentLedger(t)}.tell(context.Background(), "alpha", notice, turnInterrupted("wait-1"))

	forgotten := make(chan struct{})
	go func() {
		forgetCtx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		forget(forgetCtx)
		close(forgotten)
	}()

	select {
	case <-forgotten:
	case <-time.After(time.Second):
		t.Fatal("the sign-in forget ignored its context and waited for the stalled gateway")
	}
}

type stalledNoticeSink struct {
	fakeGateway

	release chan struct{}
}

func (s *stalledNoticeSink) Notify(ctx context.Context, _ contracts.Conversation, _ i18n.Language, _ contracts.Notice) (contracts.MessageID, error) {
	select {
	case <-s.release:
	case <-ctx.Done():
	}
	return "", nil
}
