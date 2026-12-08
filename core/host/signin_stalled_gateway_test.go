//go:build !windows

package host

import (
	"context"
	"io"
	"os"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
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

func silentLedger(t *testing.T) *operatorPostLedger {
	t.Helper()
	ledger := newOperatorPostLedger(t.TempDir())
	ledger.write = func(string, []byte, os.FileMode) error { return nil }
	return ledger
}

func TestAStalledGatewayDoesNotHoldTheSignInTellOfAnAbandonableWait(t *testing.T) {
	gateway := &stalledNoticeSink{release: make(chan struct{})}
	t.Cleanup(func() { close(gateway.release) })
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "alpha", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
	table := &sessionTable{m: map[string]*sessionDriver{"alpha": driver}}
	notice := contracts.Notice{Code: contracts.CodeMCPSignInRequired}
	returned := make(chan func(), 1)

	go func() {
		returned <- operatorSignInNotice{table: table, ledger: silentLedger(t)}.tell(context.Background(), "alpha", notice, turnInterrupted("wait-1"))
	}()

	select {
	case forget := <-returned:
		forget()
	case <-time.After(2 * time.Second):
		t.Fatal("the sign-in tell waited for a stalled gateway, the connection path must not be held")
	}
}

func TestAStalledOperatorDoesNotHoldTheSignInPost(t *testing.T) {
	gateway := &stalledOperatorGateway{release: make(chan struct{})}
	t.Cleanup(func() { close(gateway.release) })
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "alpha", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
	table := &sessionTable{m: map[string]*sessionDriver{"alpha": driver}}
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
