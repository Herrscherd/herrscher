//go:build !windows

package daemonlink_test

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

func served(t *testing.T, commands daemontest.DispatcherFunc) (runtimedir.Layout, string) {
	t.Helper()
	layout := runtimetest.Layout(t)
	path := daemonlink.CommandPath(layout, "inst")
	daemontest.Serve(t, layout, path, commands)
	return layout, path
}

func TestACommandRunsInTheDaemon(t *testing.T) {
	daemon := &daemontest.Recorder{Out: "worker created"}
	layout, path := served(t, daemon.Dispatch)
	argv := []string{"session", "seed", "--name", "orchestrator", "--task", "read only"}
	out, handled, err := daemonlink.Forward(t.Context(), layout, path, argv)
	if err != nil || !handled || out != daemon.Out {
		t.Fatalf("Forward = %q, handled %v, %v, want %q", out, handled, err, daemon.Out)
	}
	if !slices.Equal(daemon.Argv, argv) {
		t.Fatalf("argv = %v, want %v unaltered", daemon.Argv, argv)
	}
}

func TestTheDaemonsRefusalKeepsItsWording(t *testing.T) {
	daemon := &daemontest.Recorder{Err: errors.New(`unknown command "nope"`)}
	layout, path := served(t, daemon.Dispatch)
	out, handled, err := daemonlink.Forward(t.Context(), layout, path, []string{"nope"})
	if !handled || err == nil || err.Error() != `unknown command "nope"` || out != "" {
		t.Fatalf("Forward = %q, handled %v, %v, want the daemon's own refusal", out, handled, err)
	}
}

func TestForwardLeavesTheCommandToTheCallerWithoutADaemon(t *testing.T) {
	layout := runtimetest.Layout(t)
	out, handled, err := daemonlink.Forward(t.Context(), layout, daemonlink.CommandPath(layout, "inst"), []string{"whatever"})
	if handled || err != nil || out != "" {
		t.Fatalf("Forward = %q, handled %v, %v, want the command left to the caller", out, handled, err)
	}
}

type streamedFailureError struct {
	text string
}

func (f streamedFailureError) Error() string { return "refused by the vendor" }

func (f streamedFailureError) PartialOutput() string { return f.text }

func TestThePartialOutputCrossesTheSocket(t *testing.T) {
	daemon := &daemontest.Recorder{Err: streamedFailureError{text: "partial answer"}}
	layout, path := served(t, daemon.Dispatch)
	_, err := daemonlink.Dispatch(t.Context(), layout, path, []string{"session", "seed"})
	partial, ok := errors.AsType[cli.PartialError](err)
	if !ok || partial.PartialOutput() != "partial answer" {
		t.Fatalf("Dispatch = %v, want the output produced before the failure", err)
	}
}

type noticedFailureError struct{}

func (noticedFailureError) Error() string { return "the turn was interrupted" }

func (noticedFailureError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeTurnInterrupted}
}

func TestTheNoticeOfAFailureCrossesTheSocket(t *testing.T) {
	daemon := &daemontest.Recorder{Err: noticedFailureError{}}
	layout, path := served(t, daemon.Dispatch)
	_, err := daemonlink.Dispatch(t.Context(), layout, path, []string{"session", "seed"})
	noticed, ok := errors.AsType[contracts.NoticeError](err)
	if !ok || noticed.Notice().Code != contracts.CodeTurnInterrupted {
		t.Fatalf("Dispatch = %v, want the notice of the daemon", err)
	}
}

func TestACommandCarriesTheLanguageOfTheClient(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_LANG", "")
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	if err := os.WriteFile(filepath.Join(stateDir, "config.json"), []byte(`{"language":"fr"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var seen i18n.Language
	layout, path := served(t, func(ctx context.Context, _ []string) (string, error) {
		seen = clitext.CallerLanguage(ctx, func() i18n.Language { return i18n.English })
		return "", nil
	})
	if _, err := daemonlink.Dispatch(t.Context(), layout, path, []string{"session", "scrollback", "api"}); err != nil {
		t.Fatal(err)
	}
	if seen != i18n.French {
		t.Fatalf("the daemon saw %v, want the language of the client configuration", seen)
	}
}

func TestACancelledCommandStopsWaitingForASilentDaemon(t *testing.T) {
	layout := runtimetest.Layout(t)
	path := daemonlink.CommandPath(layout, "inst")
	ctx, cancel := context.WithCancel(t.Context())
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	daemontest.Handle(t, path, func(net.Conn) {
		cancel()
		<-release
	})
	result := make(chan error, 1)
	go func() {
		_, err := daemonlink.Dispatch(ctx, layout, path, []string{"status"})
		result <- err
	}()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Dispatch = %v, want the cancellation", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the command stayed blocked on a silent daemon after its context was cancelled")
	}
}

func TestAClientWithoutAnInstanceIDSaysSoAndDialsNoSocket(t *testing.T) {
	layout := runtimetest.Layout(t)
	dialed := make(chan struct{}, 1)
	for _, stem := range []string{"herrscher-command-", "herrscher-events-"} {
		daemontest.Handle(t, layout.Socket(stem), func(net.Conn) { dialed <- struct{}{} })
	}
	_, commandErr := daemonlink.Dispatch(t.Context(), layout, daemonlink.CommandPath(layout, ""), []string{"session", "list"})
	if !daemonlink.IsNotRunning(commandErr) {
		t.Fatalf("Dispatch = %v, want no daemon running", commandErr)
	}
	_, eventsErr := daemonlink.Subscribe(t.Context(), layout, "", protocol.EventCursor{})
	assertNamesNoSocket(t, commandErr)
	assertNamesNoSocket(t, eventsErr)
	select {
	case <-dialed:
		t.Fatal("a client without an instance id dialed the socket of an empty id")
	default:
	}
}

func assertNamesNoSocket(t *testing.T, err error) {
	t.Helper()
	for lang, want := range map[i18n.Language]string{
		i18n.English: "has recorded no instance id yet",
		i18n.French:  "n'a encore enregistré aucun identifiant d'instance",
	} {
		text, ok := clitext.NewMessages().ErrorText(lang, err)
		if !ok || !strings.Contains(text, want) || strings.Contains(text, "herrscher-command-") {
			t.Errorf("%s text = %q, want %q and no socket path", lang, text, want)
		}
	}
}

func TestTheEventsOfADeadDaemonAreUnreachable(t *testing.T) {
	layout := runtimetest.Layout(t)
	path := daemonlink.EventsPath(layout, "inst")
	for name, prepare := range map[string]func(){
		"absent socket": func() {},
		"dead socket":   func() { daemontest.Dead(t, path) },
	} {
		t.Run(name, func(t *testing.T) {
			prepare()
			_, err := daemonlink.Subscribe(t.Context(), layout, "inst", protocol.EventCursor{})
			failure, ok := errors.AsType[*daemonlink.EventsError](err)
			if !ok || failure.Path != path {
				t.Fatalf("Subscribe = %v, want the unreachable events socket %q", err, path)
			}
		})
	}
}
