package sessioncmd

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

type recordedSession struct {
	entry        roster.Entry
	mode         string
	participants []string
	entries      []transcripts.Entry
}

type recorded map[string]recordedSession

func (r recorded) Entries() []roster.Entry {
	entries := make([]roster.Entry, 0, len(r))
	for name := range r {
		entries = append(entries, r[name].entry)
	}
	return entries
}

func (r recorded) Rows() []protocol.SessionRow {
	rows := make([]protocol.SessionRow, 0, len(r))
	for name := range r {
		rows = append(rows, protocol.SessionRow{Name: name})
	}
	return rows
}

func (r recorded) DetailedRows(context.Context) []protocol.SessionRow {
	rows := r.Rows()
	for idx := range rows {
		rows[idx].Branch = "read"
	}
	return rows
}

func (r recorded) Row(name string) (protocol.SessionRow, bool) {
	_, found := r[name]
	return protocol.SessionRow{Name: name}, found
}

func (r recorded) DetailedRow(_ context.Context, name string) (protocol.SessionRow, bool) {
	row, found := r.Row(name)
	row.Branch = "read"
	return row, found
}

func (r recorded) Participants(name string) []string { return r[name].participants }

func (r recorded) Mode(name string) (string, bool) {
	session, found := r[name]
	return session.mode, found
}

func (r recorded) Conversation(name string) ([]transcripts.Entry, bool) {
	session, found := r[name]
	return session.entries, found
}

func (r recorded) LastEntries(name string, limit int) []transcripts.Entry {
	entries := r[name].entries
	return entries[max(len(entries)-limit, 0):]
}

func readIn(t *testing.T, sessions recorded, lang i18n.Language, args ...string) (string, error) {
	t.Helper()
	return readAs(t.Context(), t, sessions, lang, args...)
}

func readAs(ctx context.Context, t *testing.T, sessions recorded, lang i18n.Language, args ...string) (string, error) {
	t.Helper()
	return dispatch(ctx, t, func(messages *clitext.Messages, name naming) []command.Command {
		return Reads(name, ReadNeeds{Messages: messages, Language: func() i18n.Language { return lang }, Roster: sessions, Conversations: sessions})
	}, lang, args...)
}

func requireRead(t *testing.T, sessions recorded, args ...string) string {
	t.Helper()
	out, err := readIn(t, sessions, i18n.English, args...)
	if err != nil {
		t.Fatalf("session %s: %v", strings.Join(args, " "), err)
	}
	return out
}

func decoded[T any](t *testing.T, out string) T {
	t.Helper()
	var value T
	if err := json.Unmarshal([]byte(out), &value); err != nil {
		t.Fatalf("not the expected JSON: %v (%q)", err, out)
	}
	return value
}

func TestListTellsThatNoSessionIsActive(t *testing.T) {
	for lang, want := range map[i18n.Language]string{
		i18n.English:     "No active sessions.",
		i18n.French:      "Aucune session active.",
		i18n.Language(0): "No active sessions.",
	} {
		if out, err := readIn(t, make(recorded), lang, "list"); err != nil || out != want {
			t.Fatalf("empty list in %s = %q, err = %v, want %q", lang, out, err, want)
		}
	}
	if out := requireRead(t, make(recorded), "list", "--json"); out != "[]" {
		t.Fatalf("empty list as JSON = %q, want []", out)
	}
}

func TestListShowsEachSessionWithItsChannel(t *testing.T) {
	sessions := recorded{"demo": {entry: roster.Entry{Name: "demo", Type: "text", Channel: "<#c1>"}}}
	if out, err := readIn(t, sessions, i18n.French, "list"); err != nil || out != "Sessions actives :\n• demo (text) <#c1>\n" {
		t.Fatalf("list in French = %q, err = %v", out, err)
	}
}

func TestListShowsTheStateOfThePullRequest(t *testing.T) {
	for want, pull := range map[string]roster.PullRequest{
		"• demo (text) c1 PR #42 draft\n":        {Number: 42, State: contracts.PullRequestOpen, Draft: true},
		"• demo (text) c1 PR #7 merged\n":        {Number: 7, State: contracts.PullRequestMerged},
		"• demo (text) c1 PR #9 unknown state\n": {Number: 9},
		"• demo (text) c1\n":                     {},
	} {
		sessions := recorded{"demo": {entry: roster.Entry{Name: "demo", Type: "text", Channel: "c1", PullRequest: pull}}}
		if out := requireRead(t, sessions, "list"); !strings.HasSuffix(out, want) {
			t.Fatalf("list = %q, want the line %q", out, want)
		}
	}
}

func TestOnlyTheJSONFormReadsTheDetails(t *testing.T) {
	sessions := recorded{"demo": {}}
	rows := decoded[[]protocol.SessionRow](t, requireRead(t, sessions, "list", "--json"))
	if len(rows) != 1 || rows[0].Name != "demo" || rows[0].Branch != "read" {
		t.Fatalf("list as JSON = %+v, want demo with its details", rows)
	}
	row := decoded[protocol.SessionRow](t, requireRead(t, sessions, "who", "--name", "demo", "--json"))
	if row.Name != "demo" || row.Branch != "read" {
		t.Fatalf("who as JSON = %+v, want demo with its details", row)
	}
}

func TestWhoListsTheParticipants(t *testing.T) {
	out := requireRead(t, recorded{"demo": {participants: []string{"h1", "h2"}}}, "who", "--name", "demo")
	if !strings.Contains(out, "demo") || !strings.HasSuffix(out, "• <@h1>\n• <@h2>\n") {
		t.Fatalf("who = %q, want both participants of demo", out)
	}
}

func TestWhoTellsThatNobodyWrote(t *testing.T) {
	for lang, want := range map[i18n.Language]string{
		i18n.English: "Nobody has written in this session yet.",
		i18n.French:  "Personne n'a encore écrit dans cette session.",
	} {
		if out, err := readIn(t, recorded{"demo": {}}, lang, "who", "--name", "demo"); err != nil || out != want {
			t.Fatalf("who in %s = %q, err = %v, want %q", lang, out, err, want)
		}
	}
}

func TestGetModeAnswersTheStoredStance(t *testing.T) {
	if out := requireRead(t, recorded{"demo": {mode: "strict"}}, "get-mode", "--name", "demo"); out != "strict" {
		t.Fatalf("mode = %q, want strict", out)
	}
}

func TestAReadRefusesASessionNobodyRecorded(t *testing.T) {
	for _, args := range [][]string{
		{"who", "--name", "ghost"},
		{"who", "--name", "ghost", "--json"},
		{"get-mode", "--name", "ghost"},
		{"history", "--name", "ghost"},
	} {
		_, err := readIn(t, make(recorded), i18n.English, args...)
		var missing *roster.NotFoundError
		if !errors.As(err, &missing) || missing.Name != "ghost" {
			t.Fatalf("session %s = %v, want ghost told as not found", strings.Join(args, " "), err)
		}
	}
}
