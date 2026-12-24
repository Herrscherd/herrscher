package host

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type streamedFailureError struct {
	text string
}

func (f streamedFailureError) Error() string { return "refused by the vendor" }

func (f streamedFailureError) PartialOutput() string { return f.text }

func TestThePartialOutputCrossesTheSocket(t *testing.T) {
	sock := testSocketPath(t, "p.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	failed := streamedFailureError{text: "partial answer"}
	serveTestCommandSocket(ctx, t, isolatedRuntimeDir(t), sock, dispatcherFunc(func(context.Context, []string) (string, error) {
		return "", failed
	}), defaultCommandReadTimeout)

	_, handled, err := dispatchLiveCommand(ctx, clitext.NewMessages(), isolatedRuntimeDir(t), sock, []string{"session", "seed", "--name", "first"})
	partial, ok := errors.AsType[cli.PartialError](err)
	if !handled || !ok {
		t.Fatalf("socket returned handled=%v err=%v, want a partial failure", handled, err)
	}
	if got := partial.PartialOutput(); got != "partial answer" {
		t.Fatalf("PartialOutput() = %q, want the output produced before the failure", got)
	}
}
