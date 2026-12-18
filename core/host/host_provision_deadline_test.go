package host

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const blockingStepSeconds = "1"

type blockingRunner struct{}

func (blockingRunner) Command(ctx context.Context, _ string, _ ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "sleep", blockingStepSeconds)
}

func (blockingRunner) Copy(ctx context.Context, _, _ string) *exec.Cmd {
	return exec.CommandContext(ctx, "sleep", blockingStepSeconds)
}

func (blockingRunner) Describe() string { return "blocking" }

func TestProvisionVerbStopsAtItsLimit(t *testing.T) {
	st := state.NewState(t.TempDir() + "/s.json")
	if err := st.AddHost(state.Host{Name: "build1", SSH: "me@b1", HostKey: "key", KnownHosts: "known"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSource(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	open := func(*hostMessages, languageSource, io.Writer, RuntimeLayout, state.Host) (hostRunner, error) {
		return blockingRunner{}, nil
	}
	cmd, err := provisionVerb(50*time.Millisecond, open, newHostMessages(), clitext.NewMessages(), fixedLanguageSource(i18n.English), io.Discard, st, RuntimeLayout{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = cmd.Run(t.Context(), contracts.Input{Args: map[string]string{paramName: "build1"}})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("provision past its limit answered %v, want the deadline", err)
	}
	wrapped, ok := errors.AsType[*hostWrapError](err)
	if !ok || string(wrapped.Key()) != string(msgProvisionDeadline) {
		t.Fatalf("provision past its limit answered %v, want the deadline message", err)
	}
	if !strings.Contains(err.Error(), "50ms") {
		t.Fatalf("deadline message %q does not name the limit 50ms", err.Error())
	}
}
