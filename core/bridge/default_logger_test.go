package bridge

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

type failingCloseBackend struct{ plainBackend }

func (failingCloseBackend) Close() error { return errors.New("close refused") }

type capturedStderr struct {
	data []byte
	err  error
}

func TestRunUntilClosedWithoutLoggerWritesItsWarningsToStderr(t *testing.T) {
	t.Setenv(obs.EnvLevel, "")
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stderr
	os.Stderr = writer
	defer func() { os.Stderr = original }()

	captured := make(chan capturedStderr, 1)
	go func() {
		data, readErr := io.ReadAll(reader)
		captured <- capturedStderr{data: data, err: readErr}
	}()

	input := make(chan contracts.Event)
	close(input)
	factory := func(string) (backend.Backend, error) { return failingCloseBackend{}, nil }
	runErr := RunUntilClosed(context.Background(), nil, Session{Channel: "chan", Dir: t.TempDir(), Skills: testSkills()}, factory, nil, input, make(chan contracts.Event, 1))

	os.Stderr = original
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	stderr := <-captured
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if runErr != nil {
		t.Fatal(runErr)
	}
	if stderr.err != nil {
		t.Fatal(stderr.err)
	}
	if !strings.Contains(string(stderr.data), "close failed") || !strings.Contains(string(stderr.data), "close refused") {
		t.Fatalf("the close warning did not reach stderr, got %q", stderr.data)
	}
}
