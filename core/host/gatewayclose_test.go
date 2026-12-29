package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type closingGateway struct {
	gateway.Gateway

	startErr      func() error
	err           error
	closed        bool
	hasDeadline   bool
	canceled      bool
	startCanceled bool
}

func (g *closingGateway) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: "closing"}
}

func (g *closingGateway) Close(ctx context.Context) error {
	g.closed = true
	_, g.hasDeadline = ctx.Deadline()
	g.canceled = ctx.Err() != nil
	g.startCanceled = g.startErr != nil && g.startErr() != nil
	return g.err
}

func TestCloseGatewaysClosesEveryCloserWithALiveDeadline(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	cancel()
	first := &closingGateway{}
	failing := &closingGateway{err: errors.New("stuck")}
	plain := struct{ gateway.Gateway }{}

	closeGateways(parent, []gateway.Gateway{first, plain, failing}, discardLogger())

	for name, chatGateway := range map[string]*closingGateway{"first": first, "failing": failing} {
		if !chatGateway.closed {
			t.Fatalf("%s gateway was not closed", name)
		}
		if !chatGateway.hasDeadline {
			t.Fatalf("%s gateway closed without a deadline", name)
		}
		if chatGateway.canceled {
			t.Fatalf("%s gateway closed with the cancelled run context", name)
		}
	}
}

func TestRunHubClosesItsGatewaysWhenTheStateCannotLoad(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(statePath, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	chatGateway := &closingGateway{}

	err := RunHub(context.Background(), clitext.NewMessages(), nil, []gateway.Gateway{chatGateway}, Options{StatePath: statePath, Runtime: isolatedRuntimeDir(t)})

	if err == nil {
		t.Fatal("RunHub accepted a corrupt state file")
	}
	if !chatGateway.closed {
		t.Fatal("RunHub returned without closing its gateways")
	}
}

func TestRunHubCancelsTheStartContextBeforeClosingItsGateways(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(statePath, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	chatGateway := &closingGateway{startErr: ctx.Err}

	err := RunHub(ctx, clitext.NewMessages(), nil, []gateway.Gateway{chatGateway}, Options{StatePath: statePath, Runtime: isolatedRuntimeDir(t)})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("RunHub must return the cancellation of its run context, got %v", err)
	}
	if !chatGateway.closed {
		t.Fatal("RunHub returned without closing its gateways")
	}
	if !chatGateway.startCanceled {
		t.Fatal("the gateway was closed while its start context was still live")
	}
}
