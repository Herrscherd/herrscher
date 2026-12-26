package sessioncmd

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/framestest"
)

func followed(t *testing.T, journal *eventjournal.Journal, lang i18n.Language, args ...string) (string, error) {
	t.Helper()
	declare := func(messages *clitext.Messages, name naming) []contracts.Command {
		needs := WatchNeeds{Messages: messages, Recorded: func(name string) bool { return name == "a" }, Events: journal}
		return []contracts.Command{Watch(name, needs), Attach(name, needs)}
	}
	return dispatch(t.Context(), t, declare, lang, args...)
}

func TestWatchAndAttachReadTheEventsTheDaemonKeeps(t *testing.T) {
	journal := eventjournal.New(time.UnixMicro(1000))
	first := journal.Record("a", contracts.Event{T: eventwire.EventHuman, Text: "q"})
	journal.Record("a", contracts.Event{T: eventwire.EventStatus, Text: "x"})
	for _, verb := range []string{verbWatch, verbAttach} {
		read := func(args ...string) []protocol.EventFrame {
			out, err := followed(t, journal, i18n.English, append([]string{verb}, args...)...)
			if err != nil {
				t.Fatalf("session %s %v: %v", verb, args, err)
			}
			var events []protocol.EventFrame
			if err := json.Unmarshal([]byte(out), &events); err != nil {
				t.Fatalf("session %s prints %q: %v", verb, out, err)
			}
			return events
		}
		if got := read("A"); !framestest.Same(got, "human:q", "status:x", "caught_up:running") {
			t.Errorf("%s reads the current turn as %v", verb, framestest.Texts(got))
		}
		if got := read("a", "--since", strconv.FormatUint(first.Seq, 10)); !framestest.Same(got, "status:x", "caught_up:running") {
			t.Errorf("%s since the first event reads %v", verb, framestest.Texts(got))
		}
	}
}

func TestWatchRefusesAnUnknownSessionAndAnUnreadableSince(t *testing.T) {
	journal := eventjournal.New(time.UnixMicro(1000))
	var missing *roster.NotFoundError
	if _, err := followed(t, journal, i18n.English, verbWatch, "ghost"); !errors.As(err, &missing) || missing.Name != "ghost" {
		t.Fatalf("watching an unknown session = %v, want it named as not found", err)
	}
	if _, err := followed(t, journal, i18n.English, verbWatch, "a", "--since", "abc"); err == nil || !strings.Contains(err.Error(), "abc") {
		t.Fatalf("watching since a word = %v, want the word refused", err)
	}
}

func TestWatchLeavesTheTranscriptReplayToTheLocalClient(t *testing.T) {
	journal := eventjournal.New(time.UnixMicro(1000))
	for _, flag := range []string{WatchHistory, WatchSinceTurn} {
		_, err := followed(t, journal, i18n.French, verbWatch, "a", "--"+flag, "1")
		told, translated := clitext.NewMessages().ErrorText(i18n.French, err)
		if !errors.Is(err, errReplayIsLocal) || !translated || !strings.Contains(told, "CLI local") {
			t.Errorf("session watch --%s = %q, want the local only refusal in French", flag, told)
		}
	}
}

func TestParseWatchTakesTheNameOnceAndKeepsTheRest(t *testing.T) {
	input, err := ParseWatch(clitext.NewMessages(), "session", []string{"a", "extra", "--history", "3"})
	if err != nil {
		t.Fatal(err)
	}
	if input.Get(WatchName) != "a" || input.Get(WatchHistory) != "3" || len(input.Rest) != 1 || input.Rest[0] != "extra" {
		t.Fatalf("parsed input = %+v, want the session a, its history and one word left", input)
	}
}
