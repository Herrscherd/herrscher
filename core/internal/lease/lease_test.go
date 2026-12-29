package lease

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
)

type closing struct{ closed int }

func (c *closing) Respond(context.Context, contracts.Prompt, func(backend.Event)) (string, error) {
	return "", nil
}

func (c *closing) Close() error {
	c.closed++
	return errors.New("close failed")
}

func TestCloseReleasesOnceAndKeepsTheInnerError(t *testing.T) {
	inner := &closing{}
	releases := 0
	engine := Wrap(inner, func() { releases++ })
	if err := engine.Close(); err == nil || err.Error() != "close failed" {
		t.Fatalf("Close error = %v, want the inner error", err)
	}
	if err := engine.Close(); err == nil {
		t.Fatal("second Close error = nil, want the inner error again")
	}
	if releases != 1 {
		t.Fatalf("release ran %d times, want 1", releases)
	}
}

func TestUnwrapReturnsTheInnerBackend(t *testing.T) {
	inner := &closing{}
	if got := Unwrap(Wrap(inner, func() {})); got != backend.Backend(inner) {
		t.Fatalf("Unwrap = %v, want the inner backend", got)
	}
	if got := Unwrap(inner); got != backend.Backend(inner) {
		t.Fatalf("Unwrap of a bare backend = %v, want it unchanged", got)
	}
}
