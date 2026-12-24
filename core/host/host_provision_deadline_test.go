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
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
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
	open := func(*clitext.Messages, languageSource, io.Writer, RuntimeLayout, *runner.SSHVersion, state.Host) (hostRunner, error) {
		return blockingRunner{}, nil
	}
	family := hostFamily{messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), lang: fixedLanguageSource(i18n.English), warn: io.Discard, store: st}
	_, err := family.provisionRun(50*time.Millisecond, open)(t.Context(), contracts.Input{Args: map[string]string{paramName: "build1"}})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("provision past its limit answered %v, want the deadline", err)
	}
	wrapped, ok := errors.AsType[*localized.Error](err)
	if !ok || string(wrapped.Key()) != string(clitext.ProvisionDeadline) {
		t.Fatalf("provision past its limit answered %v, want the deadline message", err)
	}
	if !strings.Contains(err.Error(), "50ms") {
		t.Fatalf("deadline message %q does not name the limit 50ms", err.Error())
	}
}

func TestAddVerbPastItsBoundNamesItsLimit(t *testing.T) {
	st := state.NewState(t.TempDir() + "/s.json")
	family := hostFamily{messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), lang: fixedLanguageSource(i18n.English), warn: io.Discard, store: st}
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	_, err := family.addRun(ctx, contracts.Input{Args: map[string]string{paramName: "build1", "ssh": "me@203.0.113.1", "workspace": "/srv/work", paramAllowAll: "true"}})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("add past its bound answered %v, want the deadline", err)
	}
	wrapped, ok := errors.AsType[*hostStepError](err)
	if !ok || wrapped.key != clitext.AddDeadline {
		t.Fatalf("add past its bound answered %v, want the add deadline message", err)
	}
	if !strings.Contains(err.Error(), hostAddLimit.String()) {
		t.Fatalf("deadline message %q does not name the bound %v", err.Error(), hostAddLimit)
	}
	if !strings.Contains(err.Error(), "reaching the host over ssh") {
		t.Fatalf("deadline message %q does not name the step it stopped at", err.Error())
	}
}
