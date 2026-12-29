package sessioncmd

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/board"
)

type boardStub struct {
	infos  []contracts.SessionInfo
	lines  []gateway.ScrollbackLine
	rows   []board.Row
	marked []string
	read   []string
}

func (s *boardStub) All(context.Context) []contracts.SessionInfo { return s.infos }

func (s *boardStub) Scrollback(name string) []gateway.ScrollbackLine {
	s.read = append(s.read, name)
	return s.lines
}

func (s *boardStub) Rows(context.Context) []board.Row { return s.rows }

func (s *boardStub) Mark(name string) { s.marked = append(s.marked, name) }

func (s *boardStub) run(t *testing.T, lang i18n.Language, args ...string) string {
	t.Helper()
	declare := func(_ *clitext.Messages, name naming) []command.Command {
		return BoardCommands(name, BoardNeeds{Language: speaking(lang), Infos: s, Board: s, Looks: s})
	}
	out, err := dispatch(t.Context(), t, declare, lang, args...)
	if err != nil {
		t.Fatalf("session %v: %v", args, err)
	}
	return out
}

func TestInfoPrintsTheSessionsAsTheGatewaysReadThem(t *testing.T) {
	stub := &boardStub{infos: []contracts.SessionInfo{{Name: "alpha", ContextWindow: 400_000}}}
	want, err := json.Marshal(stub.infos)
	if err != nil {
		t.Fatal(err)
	}
	if got := stub.run(t, i18n.English, verbInfo); got != string(want) {
		t.Fatalf("info = %s, want %s", got, want)
	}
}

func TestOverviewPrintsARowForEachSession(t *testing.T) {
	stub := &boardStub{rows: []board.Row{
		{
			Name: "alpha", Title: "Refacto auth", Vendor: "banyan", Branch: "session/alpha", Account: "work", Gateways: []string{"chat"},
			State: board.Review, Cost: new(0.5), LastTs: "t2", LastDoneTs: "t1", LastText: "ok",
		},
		{Name: "beta", Host: "box", State: board.Unknown, Incomplete: true},
	}}
	want := `[{"name":"alpha","title":"Refacto auth","vendor":"banyan","host":"","branch":"session/alpha","account":"work","gateways":["chat"],` +
		`"state":"review","cost":0.5,"last_ts":"t2","last_done_ts":"t1","last_text":"ok"},` +
		`{"name":"beta","vendor":"","host":"box","branch":"","account":"","gateways":null,"state":"unknown","incomplete":true}]`
	if got := stub.run(t, i18n.English, verbOverview); got != want {
		t.Fatalf("overview = %s, want %s", got, want)
	}
	if got := (&boardStub{}).run(t, i18n.English, verbOverview); got != "[]" {
		t.Fatalf("overview without a session = %s, want an empty list", got)
	}
}

func TestScrollbackSaysAnInterruptionInTheLanguageOfTheCaller(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		t.Run(lang.String(), func(t *testing.T) {
			stub := &boardStub{lines: []gateway.ScrollbackLine{
				{Role: "user", Text: "hi"},
				{Role: "notice", Notice: &contracts.Notice{Code: contracts.CodeTurnInterrupted}},
			}}
			lines := stub.scrollback(t, lang, "main")
			want, err := contracts.NewRenderer().Render(lang, contracts.Notice{Code: contracts.CodeTurnInterrupted})
			if err != nil {
				t.Fatal(err)
			}
			if len(lines) != 2 || lines[0].Text != "hi" || lines[0].Notice != nil {
				t.Fatalf("scrollback = %+v, want the line of the person untouched", lines)
			}
			if lines[1].Text != want || lines[1].Notice == nil || lines[1].Notice.Code != contracts.CodeTurnInterrupted {
				t.Fatalf("interruption = %+v, want %q and its code", lines[1], want)
			}
		})
	}
}

func (s *boardStub) scrollback(t *testing.T, lang i18n.Language, name string) []gateway.ScrollbackLine {
	t.Helper()
	var lines []gateway.ScrollbackLine
	if err := json.Unmarshal([]byte(s.run(t, lang, verbScrollback, "--name", name)), &lines); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.read, []string{name}) {
		t.Fatalf("read the scrollback of %v, want %s", s.read, name)
	}
	return lines
}

func TestSeenRecordsThatAPersonLooksAtTheSession(t *testing.T) {
	stub := &boardStub{}
	stub.run(t, i18n.English, verbSeen, "--name", "main")
	if len(stub.marked) != 1 || stub.marked[0] != "main" {
		t.Fatalf("marked %v, want main", stub.marked)
	}
}
