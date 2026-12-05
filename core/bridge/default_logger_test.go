package bridge

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type failingCloseBackend struct{ plainBackend }

func (failingCloseBackend) Close() error { return errors.New("close refused") }

func TestRunUntilClosedInWithoutLoggerDiscardsItsWarnings(t *testing.T) {
	input := make(chan contracts.Event)
	close(input)
	factory := func(string) (contracts.Backend, error) { return failingCloseBackend{}, nil }
	if err := RunUntilClosedIn(context.Background(), nil, t.TempDir(), nil, nil, factory, nil, "chan", input, make(chan contracts.Event, 1)); err != nil {
		t.Fatal(err)
	}
}
