package backstage_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/backstage"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

type family struct {
	sessions map[string]backstage.Session
	parents  map[string]string
	journals map[string][]transcripts.Entry
	damaged  map[string]int
}

func newFamily() *family {
	return &family{
		sessions: make(map[string]backstage.Session),
		parents:  make(map[string]string),
		journals: make(map[string][]transcripts.Entry),
		damaged:  make(map[string]int),
	}
}

func (f *family) add(name, parent string, closed ...backstage.Closed) {
	f.sessions[name] = backstage.Session{Person: "sam", Closed: closed}
	f.parents[name] = parent
}

func (f *family) told(transcript, stamp, from, text string, kind exchange.Genre) {
	f.journals[transcript] = append(f.journals[transcript], transcripts.Entry{Ts: stamp, From: from, Text: text, Genre: kind})
}

func (f *family) Find(name string) (backstage.Session, bool) {
	session, found := f.sessions[name]
	return session, found
}

func (f *family) Children(name string) []string {
	var children []string
	for child, parent := range f.parents {
		if parent == name {
			children = append(children, child)
		}
	}
	slices.Sort(children)
	return children
}

func (f *family) Exchanges(transcript string, newest int) ([]transcripts.Entry, int) {
	entries := f.journals[transcript]
	if newest > 0 && len(entries) > newest {
		entries = entries[len(entries)-newest:]
	}
	return entries, f.damaged[transcript]
}

func readableExcept(hidden ...string) backstage.Readable {
	return func(_ context.Context, session string) (bool, error) {
		return !slices.Contains(hidden, session), nil
	}
}

func mustRead(t *testing.T, record backstage.Record, readable backstage.Readable, session string, limit int) backstage.View {
	t.Helper()
	view, err := backstage.New(record, readable).Read(t.Context(), session, limit)
	if err != nil {
		t.Fatalf("read the backstage of %s: %v", session, err)
	}
	return view
}

func busyFamily() *family {
	record := newFamily()
	record.add("lead", "", backstage.Closed{Name: "w2", Transcript: "w2.closed-1"})
	record.add("w1", "lead")
	record.add("w3", "lead")
	record.told("lead", "2026-01-01T10:02:00Z", "w1", "rapport w1", exchange.Report)
	record.told("w1", "2026-01-01T10:00:00Z", "lead", "brief w1", exchange.Brief)
	record.told("w2.closed-1", "2026-01-01T10:01:00Z", "lead", "brief w2", exchange.Brief)
	record.told("w3", "2026-01-01T10:04:00Z", "lead", "secret", exchange.Brief)
	return record
}

func TestReadListsExchangesOfLiveAndClosedSubAgents(t *testing.T) {
	view := mustRead(t, busyFamily(), readableExcept("w3"), "lead", 10)

	want := []backstage.Line{
		{Date: "2026-01-01T10:00:00Z", From: "lead", To: "w1", Kind: exchange.Brief, Text: "brief w1"},
		{Date: "2026-01-01T10:01:00Z", From: "lead", To: "w2", Kind: exchange.Brief, Text: "brief w2"},
		{Date: "2026-01-01T10:02:00Z", From: "w1", To: "lead", Kind: exchange.Report, Text: "rapport w1"},
	}
	if !slices.Equal(view.Lines, want) {
		t.Fatalf("lines = %+v, want %+v", view.Lines, want)
	}
	if !view.Hidden || view.Truncated {
		t.Fatalf("hidden = %v truncated = %v, want true and false", view.Hidden, view.Truncated)
	}
	if view.Session != "lead" || view.Limit != 10 {
		t.Fatalf("view of %q limited to %d, want lead and 10", view.Session, view.Limit)
	}
}

func TestReadKeepsTheNewestLinesOfTheWholeFamily(t *testing.T) {
	view := mustRead(t, busyFamily(), readableExcept(), "lead", 2)

	if !view.Truncated || len(view.Lines) != 2 || view.Lines[0].Text != "rapport w1" || view.Lines[1].Text != "secret" {
		t.Fatalf("view = %+v, want the two newest lines and truncated true", view)
	}
}

func TestReadWithoutALimitReturnsEveryLine(t *testing.T) {
	view := mustRead(t, busyFamily(), readableExcept(), "lead", 0)

	if view.Truncated || len(view.Lines) != 4 {
		t.Fatalf("view = %+v, want the four lines and truncated false", view)
	}
}

func TestReadRefusesAnUnknownSession(t *testing.T) {
	_, err := backstage.New(busyFamily(), readableExcept()).Read(t.Context(), "absent", 10)

	missing, ok := errors.AsType[*roster.NotFoundError](err)
	if !ok || missing.Name != "absent" {
		t.Fatalf("error = %v, want the unknown session named", err)
	}
}

func TestReadIsTruncatedOnlyWhenAnExchangeIsDropped(t *testing.T) {
	for _, tc := range []struct {
		name      string
		exchanges int
		truncated bool
	}{
		{name: "exactly the limit", exchanges: 2, truncated: false},
		{name: "one over the limit", exchanges: 3, truncated: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := newFamily()
			record.add("lead", "")
			record.add("w1", "lead")
			for idx := range tc.exchanges {
				record.told("w1", fmt.Sprintf("2026-01-01T10:%02d:00Z", idx), "lead", fmt.Sprintf("brief %d", idx), exchange.Brief)
			}

			view := mustRead(t, record, readableExcept(), "lead", 2)
			if view.Truncated != tc.truncated {
				t.Fatalf("truncated = %v, want %v (view %+v)", view.Truncated, tc.truncated, view)
			}
			if len(view.Lines) != 2 {
				t.Fatalf("lines = %+v, want 2", view.Lines)
			}
			if last := view.Lines[1].Text; last != fmt.Sprintf("brief %d", tc.exchanges-1) {
				t.Fatalf("newest line = %q, want brief %d", last, tc.exchanges-1)
			}
		})
	}
}

func TestReadLeavesOutTheArchiveOfASubAgentOfAnotherPerson(t *testing.T) {
	for _, tc := range []struct {
		name   string
		person string
		listed bool
	}{
		{name: "the parent's person", person: "sam", listed: true},
		{name: "no person", person: "", listed: true},
		{name: "another person", person: "alex", listed: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := newFamily()
			record.add("lead", "", backstage.Closed{Name: "w2", Transcript: "w2.closed-1", Person: tc.person})
			record.told("w2.closed-1", "2026-01-01T10:00:00Z", "lead", "brief w2", exchange.Brief)

			view := mustRead(t, record, readableExcept(), "lead", 0)
			if listed := len(view.Lines) == 1; listed != tc.listed {
				t.Fatalf("lines = %+v, want listed = %v", view.Lines, tc.listed)
			}
			if view.Hidden != !tc.listed {
				t.Fatalf("hidden = %v, want %v", view.Hidden, !tc.listed)
			}
		})
	}
}

func TestReadReachesGrandchildrenAndKeepsReadableOnesWhenAParentIsHidden(t *testing.T) {
	record := newFamily()
	record.add("lead", "")
	record.add("w1", "lead")
	record.add("w1a", "w1")
	record.told("w1a", "2026-01-01T10:05:00Z", "w1", "brief w1a", exchange.Brief)

	for _, tc := range []struct {
		name     string
		readable backstage.Readable
		hidden   bool
	}{
		{name: "everything readable", readable: readableExcept(), hidden: false},
		{name: "the child hidden", readable: readableExcept("w1"), hidden: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := mustRead(t, record, tc.readable, "lead", 10)
			if len(view.Lines) != 1 || view.Lines[0].To != "w1a" || view.Hidden != tc.hidden {
				t.Fatalf("view = %+v, want the grandchild's exchange and hidden = %v", view, tc.hidden)
			}
		})
	}
}

func TestReadStopsOnACycleOfParents(t *testing.T) {
	record := newFamily()
	record.add("x", "y")
	record.add("y", "x")
	record.told("y", "2026-01-01T10:00:00Z", "x", "brief y", exchange.Brief)

	if view := mustRead(t, record, readableExcept(), "x", 10); len(view.Lines) != 1 {
		t.Fatalf("lines = %+v, want the one line read once", view.Lines)
	}
}

func TestReadDoesNotShowALiveSessionThatReusesAClosedName(t *testing.T) {
	record := newFamily()
	record.add("lead", "", backstage.Closed{Name: "w2", Transcript: "w2.closed-1"})
	record.add("autre", "")
	record.add("w2", "autre")
	record.told("w2.closed-1", "2026-01-01T10:00:00Z", "lead", "ancien", exchange.Brief)
	record.told("w2", "2026-01-01T10:01:00Z", "autre", "nouveau", exchange.Brief)

	view := mustRead(t, record, readableExcept(), "lead", 10)
	if len(view.Lines) != 1 || view.Lines[0].Text != "ancien" {
		t.Fatalf("view = %+v, want only the closed agent's own archive", view)
	}
}

func TestReadOrdersSubSecondStampsByParsedTime(t *testing.T) {
	record := newFamily()
	record.add("lead", "")
	record.add("w1", "lead")
	record.add("w1a", "w1")
	record.told("w1", "2026-01-01T10:00:00.50001Z", "lead", "second", exchange.Brief)
	record.told("w1a", "2026-01-01T10:00:00.5Z", "w1", "premier", exchange.Report)

	view := mustRead(t, record, readableExcept(), "lead", 10)
	if len(view.Lines) != 2 || view.Lines[0].Text != "premier" || view.Lines[1].Text != "second" {
		t.Fatalf("lines = %+v, want the half second before the later sub-second stamp", view.Lines)
	}
}

func TestReadAddsUpTheUnreadableLines(t *testing.T) {
	record := busyFamily()
	record.damaged["lead"] = 1
	record.damaged["w2.closed-1"] = 2

	if view := mustRead(t, record, readableExcept(), "lead", 10); view.Unreadable != 3 {
		t.Fatalf("unreadable = %d, want 3", view.Unreadable)
	}
}

func TestReadFailsWhenTheAdmissionCannotBeDecided(t *testing.T) {
	boom := errors.New("autorisation indisponible")
	undecided := func(context.Context, string) (bool, error) { return false, boom }

	if _, err := backstage.New(busyFamily(), undecided).Read(t.Context(), "lead", 10); !errors.Is(err, boom) {
		t.Fatalf("error = %v, want the failure to decide", err)
	}
}
