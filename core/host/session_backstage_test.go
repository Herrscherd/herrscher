package host

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type backstageGateway struct {
	fanRecorder

	events []contracts.Event
}

func (g *backstageGateway) Emit(e contracts.Event) {
	g.events = append(g.events, e)
}

func TestSessionExchangeReachesTapButNoGateway(t *testing.T) {
	gateway := &backstageGateway{}
	fromBridge := make(chan contracts.Event, 1)
	var entries []state.TranscriptEntry
	var tapped []contracts.Event
	d := testDriver(driverNeeds{
		name:      "w1",
		following: followedBy(contracts.GatewaySet{Gateway: gateway, Reader: gateway}),
		link:      bridgelink.New(make(chan contracts.Event, 8), fromBridge),
		publish:   func(e contracts.Event) { tapped = append(tapped, e) },
		terms:     func() modelcatalog.Terms { return modelcatalog.Terms{Rates: spruceRates()} },
		sink:      sessionSink{Transcript: func(e state.TranscriptEntry) error { entries = append(entries, e); return nil }},
	})
	mustStartLink(t.Context(), t, d)

	sender := backlog.Handoff{Delegated: true, Exchange: exchange.Exchange{From: "lead", Genre: exchange.Brief}}
	if _, _, ok := d.prepareTurn(context.Background(), backlog.HandedOver("cherche le bug", "turn-1", sender)); !ok {
		t.Fatal("prepareTurn refused the brief")
	}

	for _, e := range gateway.events {
		if e.T == eventwire.EventHuman {
			t.Fatalf("gateway received the inter-session brief as a user message: %+v", e)
		}
	}
	if !hasHumanText(tapped, "cherche le bug") {
		t.Fatalf("tap did not receive the brief: %+v", tapped)
	}
	if len(entries) != 1 || entries[0].From != "lead" || entries[0].Genre != exchange.Brief {
		t.Fatalf("transcript entry = %+v, want from lead, genre consigne", entries)
	}
}

func TestOperatorMessageStillReachesGateways(t *testing.T) {
	gateway := &backstageGateway{}
	fromBridge := make(chan contracts.Event, 1)
	d := testDriver(driverNeeds{
		name:      "w1",
		following: followedBy(contracts.GatewaySet{Gateway: gateway, Reader: gateway}),
		link:      bridgelink.New(make(chan contracts.Event, 8), fromBridge),
		terms:     func() modelcatalog.Terms { return modelcatalog.Terms{Rates: spruceRates()} },
		sink:      sessionSink{Transcript: func(state.TranscriptEntry) error { return nil }},
	})
	mustStartLink(t.Context(), t, d)

	if _, _, ok := d.prepareTurn(context.Background(), backlog.Item{Event: contracts.Event{T: eventwire.EventInput, Text: "bonjour"}}); !ok {
		t.Fatal("prepareTurn refused the message")
	}
	if !hasHumanText(gateway.events, "bonjour") {
		t.Fatalf("gateway did not receive the operator message: %+v", gateway.events)
	}
}

func hasHumanText(events []contracts.Event, text string) bool {
	for i := range events {
		if events[i].T == eventwire.EventHuman && events[i].Text == text {
			return true
		}
	}
	return false
}

func TestBackstageListsExchangesOfLiveAndClosedSubAgents(t *testing.T) {
	st, partDir := backstageState(t)
	sessions := &sessionTable{readAdmission: func(_ context.Context, session string) error {
		if session == "w3" {
			return &accessDeniedError{Reason: "w3"}
		}
		return nil
	}}

	view, err := backstageFor(context.Background(), st, partDir, sessions, "lead", 10)
	if err != nil {
		t.Fatalf("backstageFor: %v", err)
	}
	want := []backstageLine{
		{Date: "2026-01-01T10:00:00Z", From: "lead", To: "w1", Kind: exchange.Brief, Text: "brief w1"},
		{Date: "2026-01-01T10:01:00Z", From: "lead", To: "w2", Kind: exchange.Brief, Text: "brief w2"},
		{Date: "2026-01-01T10:02:00Z", From: "w1", To: "lead", Kind: exchange.Report, Text: "rapport w1"},
	}
	if len(view.Entries) != len(want) {
		t.Fatalf("entries = %+v, want %+v", view.Entries, want)
	}
	for i := range want {
		if view.Entries[i] != want[i] {
			t.Fatalf("entry %d = %+v, want %+v", i, view.Entries[i], want[i])
		}
	}
	if !view.Hidden || view.Truncated {
		t.Fatalf("hidden = %v truncated = %v, want true and false", view.Hidden, view.Truncated)
	}
}

func TestBackstageTruncatesToTheNewestEntries(t *testing.T) {
	st, partDir := backstageState(t)
	sessions := &sessionTable{readAdmission: func(context.Context, string) error { return nil }}

	view, err := backstageFor(context.Background(), st, partDir, sessions, "lead", 2)
	if err != nil {
		t.Fatalf("backstageFor: %v", err)
	}
	if !view.Truncated || len(view.Entries) != 2 || view.Entries[0].Text != "rapport w1" || view.Entries[1].Text != "secret" {
		t.Fatalf("view = %+v, want the two newest entries and truncated true", view)
	}
}

func TestBackstageRefusesAnUnknownSession(t *testing.T) {
	st, partDir := backstageState(t)
	sessions := &sessionTable{readAdmission: func(context.Context, string) error { return nil }}

	if _, err := backstageFor(context.Background(), st, partDir, sessions, "absent", 10); err == nil {
		t.Fatal("backstageFor on an unknown session returned no error")
	}
}

func backstageState(t *testing.T) (*state.State, string) {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	partDir := t.TempDir()
	mustAdd := func(sess state.Session) {
		if err := st.AddSessionInSlot(sess, nil); err != nil {
			t.Fatal(err)
		}
	}
	mustAdd(state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c-lead", ClosedAgents: []state.ClosedAgent{{Name: "w2", Transcript: "w2.closed-1"}}})
	mustAdd(state.Session{Person: authz.LocalPersonID, Name: "w1", ChannelID: "c-w1", Parent: "lead"})
	mustAdd(state.Session{Person: authz.LocalPersonID, Name: "w3", ChannelID: "c-w3", Parent: "lead"})
	appendBackstage(t, st, partDir, "lead", state.TranscriptEntry{Ts: "2026-01-01T10:02:00Z", Role: "user", Text: "rapport w1", From: "w1", Genre: exchange.Report})
	appendBackstage(t, st, partDir, "lead", state.TranscriptEntry{Ts: "2026-01-01T10:03:00Z", Role: "user", Text: "question libre"})
	appendBackstage(t, st, partDir, "w1", state.TranscriptEntry{Ts: "2026-01-01T10:00:00Z", Role: "user", Text: "brief w1", From: "lead", Genre: exchange.Brief})
	appendBackstage(t, st, partDir, "w2.closed-1", state.TranscriptEntry{Ts: "2026-01-01T10:01:00Z", Role: "user", Text: "brief w2", From: "lead", Genre: exchange.Brief})
	appendBackstage(t, st, partDir, "w3", state.TranscriptEntry{Ts: "2026-01-01T10:04:00Z", Role: "user", Text: "secret", From: "lead", Genre: exchange.Brief})
	return st, partDir
}

func appendBackstage(t *testing.T, st *state.State, partDir, session string, entry state.TranscriptEntry) {
	t.Helper()
	if err := state.AppendTranscript(st.Log(), state.TranscriptPath(partDir, session), entry); err != nil {
		t.Fatal(err)
	}
}

func TestSpawnSenderNamesTheDelegatingParent(t *testing.T) {
	if got, want := spawnSender(spawnPlan{parent: "lead"}), (backlog.Handoff{Delegated: true, Exchange: exchange.Exchange{From: "lead", Genre: exchange.Brief}}); got != want {
		t.Fatalf("delegated spawn sender = %+v, want %+v", got, want)
	}
	if got := spawnSender(spawnPlan{}); got != (backlog.Handoff{}) {
		t.Fatalf("plain spawn sender = %+v, want none", got)
	}
}

func TestReportAndDelegateSeedTheExchangeGenre(t *testing.T) {
	var senders []backlog.Handoff
	sessions := []state.Session{
		{Name: "lead", Worktree: "/wt/lead"},
		{Name: "worker", Worktree: "/wt/worker", Parent: "lead"},
	}
	known := map[string]bool{"scripter": true}
	seed := func(_, _ string, sender backlog.Handoff) bool { senders = append(senders, sender); return true }
	c := newCoordinator(clitext.NewMessages(), &fakeCreator{}, fakeAgents{known: known}, &fakeWTC{clean: true}, fakeSessions{list: sessions}, &fakeCloser{}, seed)

	if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "worker", Summary: "ok"}); err != nil {
		t.Fatalf("report: %v", err)
	}
	if _, err := c.Delegate(context.Background(), contracts.DelegateRequest{FromSession: "lead", ToAgent: "scripter", Task: "écris"}); err != nil {
		t.Fatalf("delegate: %v", err)
	}
	want := []backlog.Handoff{
		{Exchange: exchange.Exchange{From: "worker", Genre: exchange.Report}},
		{Delegated: true, Exchange: exchange.Exchange{From: "lead", Genre: exchange.Brief}},
	}
	if len(senders) != len(want) {
		t.Fatalf("senders = %+v, want %+v", senders, want)
	}
	for i := range want {
		if senders[i] != want[i] {
			t.Fatalf("sender %d = %+v, want %+v", i, senders[i], want[i])
		}
	}
}

func TestBackstageLimitRefusesANonNumericOrNegativeValue(t *testing.T) {
	for _, raw := range []string{"abc", "-1", "1.5"} {
		_, err := backstageLimit(contracts.Input{Args: map[string]string{backstageLimitParam: raw}})
		if !errors.Is(err, errBackstageLimit) {
			t.Fatalf("backstageLimit(%q) error = %v, want errBackstageLimit", raw, err)
		}
	}
}

func TestBackstageLimitHasNoCeiling(t *testing.T) {
	limit, err := backstageLimit(contracts.Input{Args: map[string]string{backstageLimitParam: "5000"}})
	if err != nil || limit != 5000 {
		t.Fatalf("backstageLimit(5000) = %d, %v, want 5000 and nil", limit, err)
	}
}

func TestBackstageLimitZeroReturnsEveryEntry(t *testing.T) {
	st, partDir := backstageState(t)
	sessions := &sessionTable{readAdmission: func(context.Context, string) error { return nil }}

	all, err := backstageFor(context.Background(), st, partDir, sessions, "lead", 0)
	if err != nil {
		t.Fatalf("backstageFor: %v", err)
	}
	if all.Truncated || len(all.Entries) < 3 {
		t.Fatalf("view = %+v, want every entry and truncated false", all)
	}
}

func TestBackstageTruncatedOnlyWhenAnExchangeIsDropped(t *testing.T) {
	for _, tc := range []struct {
		name      string
		exchanges int
		truncated bool
	}{
		{name: "exactly the limit", exchanges: 2, truncated: false},
		{name: "one over the limit", exchanges: 3, truncated: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, partDir := exchangesOfOneSubagent(t, tc.exchanges)
			sessions := &sessionTable{readAdmission: func(context.Context, string) error { return nil }}

			view, err := backstageFor(context.Background(), st, partDir, sessions, "lead", 2)
			if err != nil {
				t.Fatalf("backstageFor: %v", err)
			}
			if view.Truncated != tc.truncated {
				t.Fatalf("truncated = %v, want %v (view %+v)", view.Truncated, tc.truncated, view)
			}
			if len(view.Entries) != min(tc.exchanges, 2) {
				t.Fatalf("entries = %+v, want %d", view.Entries, min(tc.exchanges, 2))
			}
			if last := view.Entries[len(view.Entries)-1].Text; last != fmt.Sprintf("brief %d", tc.exchanges-1) {
				t.Fatalf("newest entry = %q, want brief %d", last, tc.exchanges-1)
			}
		})
	}
}

func exchangesOfOneSubagent(t *testing.T, exchanges int) (*state.State, string) {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	partDir := t.TempDir()
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c-lead"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "w1", ChannelID: "c-w1", Parent: "lead"}, nil); err != nil {
		t.Fatal(err)
	}
	for idx := range exchanges {
		appendBackstage(t, st, partDir, "w1", state.TranscriptEntry{Ts: fmt.Sprintf("2026-01-01T10:%02d:00Z", idx), Role: "user", Text: fmt.Sprintf("brief %d", idx), From: "lead", Genre: exchange.Brief})
	}
	return st, partDir
}

func TestBackstageLeavesOutTheArchiveOfASubagentOfAnotherPerson(t *testing.T) {
	for _, tc := range []struct {
		name   string
		person string
		listed bool
	}{
		{name: "the parent's person", person: authz.LocalPersonID, listed: true},
		{name: "no person", person: "", listed: true},
		{name: "another person", person: "other-person", listed: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, partDir := closedSubagentOfPerson(t, tc.person)
			sessions := &sessionTable{readAdmission: func(context.Context, string) error { return nil }}

			view, err := backstageFor(context.Background(), st, partDir, sessions, "lead", 0)
			if err != nil {
				t.Fatalf("backstageFor: %v", err)
			}
			if listed := len(view.Entries) == 1; listed != tc.listed {
				t.Fatalf("entries = %+v, want listed = %v", view.Entries, tc.listed)
			}
			if view.Hidden != !tc.listed {
				t.Fatalf("hidden = %v, want %v", view.Hidden, !tc.listed)
			}
		})
	}
}

func closedSubagentOfPerson(t *testing.T, person string) (*state.State, string) {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	partDir := t.TempDir()
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c-lead", ClosedAgents: []state.ClosedAgent{{Name: "w2", Transcript: "w2.closed-1", Person: person}}}, nil); err != nil {
		t.Fatal(err)
	}
	appendBackstage(t, st, partDir, "w2.closed-1", state.TranscriptEntry{Ts: "2026-01-01T10:00:00Z", Role: "user", Text: "brief w2", From: "lead", Genre: exchange.Brief})
	return st, partDir
}
