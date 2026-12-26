package sessioncmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/sessionturns"
	"github.com/Herrscherd/herrscher/core/timeline"
)

func said(entries ...transcripts.Entry) recorded {
	return recorded{"alpha": {entries: entries}}
}

func threeTurns() []transcripts.Entry {
	return []transcripts.Entry{
		{Ts: "t1", Role: "user", Text: "first", TurnID: "turn_a"},
		{Ts: "t2", Role: "assistant", Text: "one", TurnID: "turn_a", TokensIn: 10, TokensOut: 4, DurMs: 1500, Cost: 0.01},
		{Ts: "t3", Role: "user", Text: "second", TurnID: "turn_b"},
		{Ts: "t4", Role: "notice", Kind: transcripts.KindTurnInterrupted, TurnID: "turn_b"},
		{Ts: "t5", Role: "assistant", Text: "seeded", TurnID: "turn_c"},
	}
}

func turnWithTools() []transcripts.Entry {
	started := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	return []transcripts.Entry{
		{Ts: "t1", Role: "user", Text: "look", TurnID: "turn_t"},
		{Ts: "t2", Role: "assistant", Text: "found", TurnID: "turn_t", Tools: []timeline.Call{
			{
				ID: "a", Tool: "read", Detail: "env.go", State: contracts.ToolCallSucceeded, StartedAt: started,
				EndedAt: new(started.Add(1500 * time.Millisecond)), DurationMs: new(int64(1500)), Tokens: 3,
			},
			{ID: "b", Tool: "grep", Detail: "TODO", State: contracts.ToolCallStarted, StartedAt: started},
		}},
	}
}

func turnsOf(t *testing.T, entries []transcripts.Entry, args ...string) []sessionturns.Turn {
	t.Helper()
	return decoded[[]sessionturns.Turn](t, requireRead(t, said(entries...), append([]string{"history", "--name", "alpha", "--json"}, args...)...))
}

func TestLogAnswersTheEntriesInOrder(t *testing.T) {
	out := requireRead(t, said(
		transcripts.Entry{Ts: "2026-07-26T14:02:00Z", Role: "user", Text: "salut", Origin: "passerelle"},
		transcripts.Entry{Ts: "2026-07-26T14:02:05Z", Role: "assistant", Text: "bonjour", Cost: 0.02},
	), "log", "--name", "alpha", "--json")
	rows := decoded[[]map[string]any](t, out)
	if len(rows) != 2 || rows[0]["role"] != "user" || rows[1]["role"] != "assistant" {
		t.Fatalf("log = %v, want the user then the assistant", rows)
	}
	if rows[0]["ts"] != "2026-07-26T14:02:00Z" || rows[0]["origin"] != "passerelle" {
		t.Fatalf("user row = %v, want its instant and its origin", rows[0])
	}
	if _, present := rows[1]["origin"]; present {
		t.Fatalf("assistant row carries an origin: %v", rows[1])
	}
}

func TestLogKeepsTheLastEntries(t *testing.T) {
	var entries []transcripts.Entry
	for idx := range logLimit + 1 {
		entries = append(entries, transcripts.Entry{Role: "user", Text: fmt.Sprintf("m%d", idx)})
	}
	if out := requireRead(t, said(entries...), "log", "--name", "alpha", "--limit", "2"); out != "user m199\nuser m200\n" {
		t.Fatalf("log of two = %q, want the two last entries", out)
	}
	out := requireRead(t, said(entries...), "log", "--name", "alpha")
	if strings.Count(out, "\n") != logLimit || !strings.HasPrefix(out, "user m1\n") {
		t.Fatalf("log without a limit has %d lines, want the last %d", strings.Count(out, "\n"), logLimit)
	}
}

func TestLogShowsTheNoticeOfAReplyWithoutText(t *testing.T) {
	sessions := said(transcripts.Entry{Ts: "t1", Role: "assistant", Displayed: "fichier refusé: big.bin"})
	if out := requireRead(t, sessions, "log", "--name", "alpha"); out != "assistant fichier refusé: big.bin\n" {
		t.Fatalf("log = %q, want the notice the human saw", out)
	}
	rows := decoded[[]map[string]json.RawMessage](t, requireRead(t, sessions, "log", "--name", "alpha", "--json"))
	if len(rows) != 1 || string(rows[0]["text"]) != `""` || string(rows[0]["displayed"]) != `"fichier refusé: big.bin"` {
		t.Fatalf("log as JSON = %s, want an empty text and the notice as displayed", rows)
	}
}

func TestLogOmitsAnEntryWithNothingShown(t *testing.T) {
	out := requireRead(t, said(
		transcripts.Entry{Ts: "t1", Role: "user", Text: "salut"},
		transcripts.Entry{Ts: "t2", Role: "assistant"},
	), "log", "--name", "alpha")
	if out != "user salut\n" {
		t.Fatalf("log = %q, want the user line alone", out)
	}
}

func TestLogOfAnUnknownSessionIsEmpty(t *testing.T) {
	for _, name := range []string{"ghost", "../../../etc/passwd", "///"} {
		if out := requireRead(t, make(recorded), "log", "--name", name, "--json"); out != "[]" {
			t.Fatalf("log of %q = %q, want []", name, out)
		}
	}
}

func TestLogShowsTheInterruptedTurnInTheCallerLanguage(t *testing.T) {
	sessions := said(
		transcripts.Entry{Role: "user", Text: "tour coupé"},
		transcripts.Entry{Role: "notice", Kind: transcripts.KindTurnInterrupted, TurnID: "t-1"},
	)
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		want, err := contracts.NewRenderer().Render(lang, contracts.Notice{Code: contracts.CodeTurnInterrupted})
		if err != nil || want == "" {
			t.Fatalf("contracts render = %q, %v; want the interruption text", want, err)
		}
		ctx := clitext.WithCallerLanguage(t.Context(), lang.String())
		out, err := readAs(ctx, t, sessions, i18n.English, "log", "--name", "alpha")
		if err != nil || !strings.Contains(out, "notice "+want) {
			t.Fatalf("log in %s = %q, err = %v, want the interrupted turn as %q", lang, out, err, "notice "+want)
		}
	}
}

func TestHistoryGroupsEntriesIntoTurns(t *testing.T) {
	turns := turnsOf(t, threeTurns())
	if len(turns) != 3 {
		t.Fatalf("want 3 turns, got %d: %+v", len(turns), turns)
	}
	first := turns[0]
	if first.TurnID != "turn_a" || first.Prompt != "first" || first.Reply != "one" || first.TokensIn != 10 || first.TokensOut != 4 || first.DurMs != 1500 {
		t.Fatalf("first turn = %+v", first)
	}
	if !turns[1].Interrupted || turns[1].Reply != "" {
		t.Fatalf("second turn should be interrupted without reply: %+v", turns[1])
	}
	if turns[2].TurnID != "turn_c" || turns[2].Prompt != "" || turns[2].Reply != "seeded" {
		t.Fatalf("a reply with its own turn id opens a turn: %+v", turns[2])
	}
}

func TestHistorySinceKeepsTheTurnsAfter(t *testing.T) {
	turns := turnsOf(t, threeTurns(), "--since", "turn_a")
	if len(turns) != 2 || turns[0].TurnID != "turn_b" {
		t.Fatalf("since turn_a = %+v, want turn_b and turn_c", turns)
	}
	if latest := turnsOf(t, threeTurns(), "--since", "turn_c"); len(latest) != 0 {
		t.Fatalf("since the last turn = %+v, want nothing", latest)
	}
}

func TestHistoryRefusesAnUnknownSince(t *testing.T) {
	_, err := readIn(t, said(threeTurns()...), i18n.English, "history", "--name", "alpha", "--since", "turn_zz")
	var invalid *cli.InvalidValueError
	if !errors.As(err, &invalid) || invalid.Value != "turn_zz" {
		t.Fatalf("err = %v, want an invalid value on turn_zz", err)
	}
}

func TestHistoryNumbersTurnsWithoutID(t *testing.T) {
	turns := turnsOf(t, []transcripts.Entry{
		{Ts: "t1", Role: "user", Text: "a"},
		{Ts: "t2", Role: "assistant", Text: "b"},
		{Ts: "t3", Role: "user", Text: "c"},
	})
	if len(turns) != 2 || turns[0].TurnID != "1" || turns[1].TurnID != "2" || turns[0].Reply != "b" {
		t.Fatalf("turns = %+v", turns)
	}
}

func TestHistoryIsToldInTheCallerLanguage(t *testing.T) {
	ctx := clitext.WithCallerLanguage(t.Context(), i18n.French.String())
	out, err := readAs(ctx, t, said(threeTurns()...), i18n.English, "history", "--name", "alpha")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"tour turn_a", "› first", "one", "1,5 s", "en sortie"} {
		if !strings.Contains(out, want) {
			t.Fatalf("history lacks %q:\n%s", want, out)
		}
	}
}

func TestHistoryAttachesALateEntryToItsTurn(t *testing.T) {
	turns := turnsOf(t, []transcripts.Entry{
		{Ts: "t1", Role: "user", Text: "first", TurnID: "turn_a"},
		{Ts: "t2", Role: "user", Text: "second", TurnID: "turn_b"},
		{Ts: "t3", Role: "assistant", Text: "late", TurnID: "turn_a"},
		{Ts: "t4", Role: "assistant", Text: "two", TurnID: "turn_b"},
	})
	if len(turns) != 2 || turns[0].Reply != "late" || turns[1].Reply != "two" {
		t.Fatalf("a late reply must join its own turn: %+v", turns)
	}
}

func TestHistoryOfAQuietSessionIsEmpty(t *testing.T) {
	if turns := turnsOf(t, nil); len(turns) != 0 {
		t.Fatalf("a session without turns = %+v, want an empty array", turns)
	}
	if out := requireRead(t, said(), "history", "--name", "alpha"); out != "No turn recorded yet." {
		t.Fatalf("empty history = %q", out)
	}
}

func TestHistoryMarksTheTurnsWhoseEndIsRecorded(t *testing.T) {
	turns := turnsOf(t, append(threeTurns(), transcripts.Entry{Ts: "t6", Role: "user", Text: "running", TurnID: "turn_d"}))
	if len(turns) != 4 {
		t.Fatalf("want 4 turns, got %d", len(turns))
	}
	for _, turn := range turns[:3] {
		if !turn.Finished {
			t.Fatalf("turn %s must be finished: %+v", turn.TurnID, turn)
		}
	}
	if turns[3].Finished {
		t.Fatalf("the running turn must not be finished: %+v", turns[3])
	}
}

func TestHistoryCarriesEachToolCallOfATurn(t *testing.T) {
	turns := turnsOf(t, turnWithTools())
	if len(turns) != 1 || len(turns[0].Tools) != 2 {
		t.Fatalf("turns = %+v, want one turn with two tool calls", turns)
	}
	done, open := turns[0].Tools[0], turns[0].Tools[1]
	if done.ID != "a" || done.Tool != "read" || done.Detail != "env.go" || done.Tokens != 3 || done.DurationMs == nil || *done.DurationMs != 1500 {
		t.Fatalf("finished call = %+v", done)
	}
	if open.ID != "b" || open.Finished() {
		t.Fatalf("open call = %+v, want unfinished", open)
	}
}

func TestHistoryNamesTheToolFields(t *testing.T) {
	out := requireRead(t, said(turnWithTools()...), "history", "--name", "alpha", "--json")
	for _, want := range []string{`"tools":[`, `"id":"a"`, `"tool":"read"`, `"duration_ms":1500`, `"started_at"`, `"tokens":3`} {
		if !strings.Contains(out, want) {
			t.Fatalf("history %s lacks %s", out, want)
		}
	}
}

func TestHistoryShowsEachToolCallLine(t *testing.T) {
	out := requireRead(t, said(turnWithTools()...), "history", "--name", "alpha")
	finished := "✓ read env.go · " + clitext.FormatDuration(i18n.English, 1500*time.Millisecond) + " · tokens: 3"
	for _, want := range []string{finished, "… grep TODO · unfinished"} {
		if !strings.Contains(out, want) {
			t.Fatalf("history lacks %q:\n%s", want, out)
		}
	}
}

func TestHistoryKeepsAToolOnlyTurn(t *testing.T) {
	entries := turnWithTools()
	entries[1].Text = ""
	if turns := turnsOf(t, entries); len(turns) != 1 || len(turns[0].Tools) != 2 {
		t.Fatalf("turns = %+v, want the tool-only reply kept with its calls", turns)
	}
}

func TestHistoryCarriesTheInjectedSizesOfATurn(t *testing.T) {
	entries := turnWithTools()
	entries[1].Injected = []contracts.InjectedPart{
		{Part: contracts.ContextMemory, Tokens: 900, Items: new(1), Keys: []string{"m1"}},
		{Part: contracts.ContextSkills, Tokens: 120},
	}
	turns := turnsOf(t, entries)
	if len(turns) != 1 || len(turns[0].Injected) != 2 {
		t.Fatalf("turns = %+v, want one turn with two injected parts", turns)
	}
	memory, skills := turns[0].Injected[0], turns[0].Injected[1]
	if memory.Part != contracts.ContextMemory || memory.Tokens != 900 || memory.Items == nil || *memory.Items != 1 || !slices.Equal(memory.Keys, []string{"m1"}) {
		t.Fatalf("memory part = %+v", memory)
	}
	if skills.Part != contracts.ContextSkills || skills.Tokens != 120 || skills.Items != nil {
		t.Fatalf("skills part = %+v", skills)
	}
}
