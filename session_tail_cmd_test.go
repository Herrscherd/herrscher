package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/sessiontail"
)

const sessionTailHistoryJSON = `[{"session":"revue","kind":"human","ts":"2026-12-01T10:00:00Z","text":"bonjour"},{"session":"revue","kind":"done","ts":"2026-12-01T10:00:05Z","text":"salut"}]`

func daemonDownError(t *testing.T) error {
	t.Helper()
	_, err := host.DaemonDispatch(context.Background(), "instance-absente-session-tail", []string{"health"})
	if !host.IsDaemonNotRunning(err) {
		t.Fatalf("want a daemon-not-running error, got %v", err)
	}
	return err
}

func noSubscription(t *testing.T) func(context.Context, string) (<-chan host.DaemonEvent, error) {
	t.Helper()
	return func(context.Context, string) (<-chan host.DaemonEvent, error) {
		t.Fatal("a history-only tail must not subscribe to events")
		return nil, nil
	}
}

func TestParseSessionTailArgsReadsEveryFlagInEitherForm(t *testing.T) {
	opts, unknown := parseSessionTailArgs([]string{"--name", "revue", "--lines=5", "--follow=false", "--json"})
	if unknown != "" {
		t.Fatalf("unexpected unknown argument %q", unknown)
	}
	if opts.name != "revue" || opts.lines != "5" || opts.follow || !opts.asJSON {
		t.Fatalf("options = %+v", opts)
	}
}

func TestParseSessionTailArgsFollowsByDefault(t *testing.T) {
	opts, _ := parseSessionTailArgs([]string{"--name=revue"})
	if !opts.follow || opts.asJSON || opts.lines != "" {
		t.Fatalf("defaults wrong: %+v", opts)
	}
}

func TestParseSessionTailArgsNamesTheArgumentItRefuses(t *testing.T) {
	for args, want := range map[string]string{
		"--bogus":        "--bogus",
		"--name":         "--name",
		"--follow=maybe": "--follow=maybe",
		"positionnel":    "positionnel",
	} {
		_, unknown := parseSessionTailArgs([]string{args})
		if unknown != want {
			t.Fatalf("args %q: unknown = %q; want %q", args, unknown, want)
		}
	}
}

func TestRunSessionTailPrintsTheHistoryWithoutFollowing(t *testing.T) {
	var sent []string
	client := sessionTailClient{
		dispatch: func(_ context.Context, _ string, argv []string) (string, error) {
			sent = argv
			return sessionTailHistoryJSON, nil
		},
		subscribe: noSubscription(t),
	}
	var stdout, stderr bytes.Buffer
	err := client.run(context.Background(), "inst", sessionTailOptions{name: "revue", lines: "2", follow: false}, i18n.English, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(sent, " ") != "session tail --name revue --lines 2" {
		t.Fatalf("dispatched %q", sent)
	}
	rows := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
	if len(rows) != 2 || !strings.Contains(rows[0], "bonjour") || !strings.Contains(rows[1], "salut") {
		t.Fatalf("stdout = %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("a history-only tail writes nothing to stderr, got %q", stderr.String())
	}
}

func TestRunSessionTailEmitsOneJSONLinePerEvent(t *testing.T) {
	client := sessionTailClient{
		dispatch:  func(context.Context, string, []string) (string, error) { return sessionTailHistoryJSON, nil },
		subscribe: noSubscription(t),
	}
	var stdout bytes.Buffer
	if err := client.run(context.Background(), "inst", sessionTailOptions{name: "revue", follow: false, asJSON: true}, i18n.English, &stdout, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
	if len(rows) != 2 {
		t.Fatalf("want 2 JSON lines, got %q", stdout.String())
	}
	var first sessiontail.Line
	if err := json.Unmarshal([]byte(rows[0]), &first); err != nil {
		t.Fatalf("first row is not JSON: %v", err)
	}
	if first.Kind != sessiontail.KindHuman || first.Text != "bonjour" || first.Session != "revue" {
		t.Fatalf("first row = %+v", first)
	}
}

func TestRunSessionTailSaysSoWhenTheSessionHasNoEventYet(t *testing.T) {
	client := sessionTailClient{
		dispatch:  func(context.Context, string, []string) (string, error) { return "[]", nil },
		subscribe: noSubscription(t),
	}
	var stdout bytes.Buffer
	if err := client.run(context.Background(), "inst", sessionTailOptions{name: "revue"}, i18n.English, &stdout, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(stdout.String()) != "No activity yet." {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestRunSessionTailFollowsOnlyTheNamedSession(t *testing.T) {
	events := make(chan host.DaemonEvent, 5)
	events <- host.DaemonEvent{Session: "autre", Event: contracts.Event{T: "human", Text: "ailleurs"}}
	events <- host.DaemonEvent{Session: "revue", Event: contracts.Event{T: "thinking", Text: "réflexion"}}
	events <- host.DaemonEvent{Session: "revue", Event: contracts.Event{T: "status", Text: "lecture de main.go"}}
	events <- host.DaemonEvent{Session: "revue", Event: contracts.Event{T: "reply", Done: true, Text: "fini"}}
	close(events)

	client := sessionTailClient{
		dispatch: func(context.Context, string, []string) (string, error) { return "[]", nil },
		subscribe: func(context.Context, string) (<-chan host.DaemonEvent, error) {
			return events, nil
		},
	}
	var stdout, stderr bytes.Buffer
	err := client.run(context.Background(), "inst", sessionTailOptions{name: "revue", follow: true, asJSON: true}, i18n.English, &stdout, &stderr)
	if !isExitStatus(err, sessionTailDownCode) {
		t.Fatalf("a closed event stream means the daemon went away, got %v", err)
	}
	rows := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
	if len(rows) != 2 {
		t.Fatalf("want the status and the end of turn only, got %q", stdout.String())
	}
	if !strings.Contains(rows[0], `"kind":"status"`) || !strings.Contains(rows[1], `"kind":"done"`) {
		t.Fatalf("rows = %q", rows)
	}
	if !strings.Contains(stderr.String(), "following revue") || !strings.Contains(stderr.String(), "stopped following revue") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunSessionTailStopsCleanlyWhenInterrupted(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := sessionTailClient{
		dispatch: func(context.Context, string, []string) (string, error) { return "[]", nil },
		subscribe: func(context.Context, string) (<-chan host.DaemonEvent, error) {
			return make(chan host.DaemonEvent), nil
		},
	}
	var stderr bytes.Buffer
	if err := client.run(ctx, "inst", sessionTailOptions{name: "revue", follow: true}, i18n.English, &bytes.Buffer{}, &stderr); err != nil {
		t.Fatalf("an interrupted tail exits cleanly, got %v", err)
	}
	if !strings.Contains(stderr.String(), "stopped following revue") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunSessionTailExitsOneWhenTheDaemonIsDown(t *testing.T) {
	down := daemonDownError(t)
	client := sessionTailClient{
		dispatch:  func(context.Context, string, []string) (string, error) { return "", down },
		subscribe: noSubscription(t),
	}
	var stderr bytes.Buffer
	err := client.run(context.Background(), "instance-absente-session-tail", sessionTailOptions{name: "revue"}, i18n.English, &bytes.Buffer{}, &stderr)
	if !isExitStatus(err, sessionTailDownCode) {
		t.Fatalf("want exit status %d, got %v", sessionTailDownCode, err)
	}
	if !strings.Contains(stderr.String(), "not running") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunSessionTailReportsAnEventSubscriptionThatCannotStart(t *testing.T) {
	down := daemonDownError(t)
	client := sessionTailClient{
		dispatch: func(context.Context, string, []string) (string, error) {
			t.Fatal("no history is asked when the events cannot be followed")
			return "", nil
		},
		subscribe: func(context.Context, string) (<-chan host.DaemonEvent, error) { return nil, down },
	}
	err := client.run(context.Background(), "instance-absente-session-tail", sessionTailOptions{name: "revue", follow: true}, i18n.English, &bytes.Buffer{}, &bytes.Buffer{})
	if !isExitStatus(err, sessionTailDownCode) {
		t.Fatalf("want exit status %d, got %v", sessionTailDownCode, err)
	}
}

func TestRunSessionTailPassesOtherDispatchErrorsThrough(t *testing.T) {
	boom := errors.New("session introuvable")
	client := sessionTailClient{
		dispatch:  func(context.Context, string, []string) (string, error) { return "", boom },
		subscribe: noSubscription(t),
	}
	if err := client.run(context.Background(), "inst", sessionTailOptions{name: "revue"}, i18n.English, &bytes.Buffer{}, &bytes.Buffer{}); !errors.Is(err, boom) {
		t.Fatalf("want the dispatch error, got %v", err)
	}
}

func isExitStatus(err error, code int) bool {
	var status exitStatusError
	return errors.As(err, &status) && status.code == code
}
