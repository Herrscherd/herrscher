package bridge

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

type failingCloseBackend struct{ plainBackend }

func (failingCloseBackend) Close() error { return errors.New("close refused") }

func TestRunUntilClosedInWithoutLoggerWritesItsWarningsToStderr(t *testing.T) {
	t.Setenv(obs.EnvLevel, "")
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stderr
	os.Stderr = writer
	defer func() { os.Stderr = original }()

	input := make(chan contracts.Event)
	close(input)
	factory := func(string) (contracts.Backend, error) { return failingCloseBackend{}, nil }
	runErr := RunUntilClosedIn(context.Background(), nil, t.TempDir(), nil, nil, factory, nil, "chan", input, make(chan contracts.Event, 1))

	os.Stderr = original
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	logged, readErr := io.ReadAll(reader)
	if runErr != nil {
		t.Fatal(runErr)
	}
	if readErr != nil {
		t.Fatal(readErr)
	}
	if !strings.Contains(string(logged), "close failed") || !strings.Contains(string(logged), "close refused") {
		t.Fatalf("the close warning did not reach stderr, got %q", logged)
	}
}
