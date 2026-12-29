package sessionview_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionview"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

type fixedCompaction struct {
	percent int
	limits  map[string]int
}

func (c fixedCompaction) PercentFor(own *int) int {
	if own != nil {
		return *own
	}
	return c.percent
}

func (c fixedCompaction) LimitFor(vendor string, window int) int {
	if window > 0 {
		return window
	}
	return c.limits[vendor]
}

func (r *rig) infosWith(compaction sessionview.Compaction, windowOf sessionview.WindowOf) *sessionview.Infos {
	return sessionview.NewInfos(sessionview.InfoNeeds{
		Store:      r.store,
		Tallies:    r.tallies,
		Journals:   r.journals,
		Branches:   r.branches,
		Compaction: compaction,
		Windows:    func() sessionview.WindowOf { return windowOf },
		Log:        slog.New(slog.DiscardHandler),
	})
}

func (r *rig) infos() *sessionview.Infos {
	return r.infosWith(fixedCompaction{}, func(state.Session) int { return 0 })
}

func infoOf(t *testing.T, infos []contracts.SessionInfo, name string) contracts.SessionInfo {
	t.Helper()
	for idx := range infos {
		if infos[idx].Name == name {
			return infos[idx]
		}
	}
	t.Fatalf("no info for %q in %+v", name, infos)
	return contracts.SessionInfo{}
}

func recordedInfo(t *testing.T, session state.Session) contracts.SessionInfo {
	t.Helper()
	return infoOf(t, newRig(t, session).infos().All(t.Context()), session.Name)
}

func carriesKey(t *testing.T, value any, key string) bool {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(printed(t, value)), &fields); err != nil {
		t.Fatal(err)
	}
	_, present := fields[key]
	return present
}

func cancelled(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

func TestAnInfoCarriesTheHostTheBranchAndTheAccountOfItsSession(t *testing.T) {
	built := newRig(
		t,
		state.Session{Name: "alpha", Worktree: "/wt/alpha", Account: "work"},
		state.Session{Name: "beta", Worktree: "/srv/beta", Host: "box", Account: "home"},
	)
	built.branches.branch = "session/alpha"
	infos := built.infos().All(t.Context())
	if alpha := infoOf(t, infos, "alpha"); alpha.Host != "" || alpha.Branch != "session/alpha" || alpha.Account != "work" {
		t.Fatalf("alpha = host %q, branch %q, account %q, want no host, session/alpha and work", alpha.Host, alpha.Branch, alpha.Account)
	}
	if beta := infoOf(t, infos, "beta"); beta.Host != "box" || beta.Branch != "" || beta.Account != "home" {
		t.Fatalf("beta = host %q, branch %q, account %q, want box, no local branch and home", beta.Host, beta.Branch, beta.Account)
	}
}

func TestAnInfoCarriesTheBaseTheTitleAndTheRepoWhenTheyAreRecorded(t *testing.T) {
	infos := newRig(
		t,
		state.Session{Name: "gamma", Base: "develop", Title: "Inventaire du protocole", Project: "shop", Repo: "api"},
		state.Session{Name: "alpha", Project: "solo"},
	).infos().All(t.Context())
	if gamma := infoOf(t, infos, "gamma"); gamma.Base != "develop" || gamma.Title != "Inventaire du protocole" || gamma.Repo != "api" {
		t.Fatalf("gamma = base %q, title %q, repo %q, want what was recorded", gamma.Base, gamma.Title, gamma.Repo)
	}
	if alpha := infoOf(t, infos, "alpha"); alpha.Base != "" || alpha.Title != "" || alpha.Repo != "" {
		t.Fatalf("alpha = base %q, title %q, repo %q, want none", alpha.Base, alpha.Title, alpha.Repo)
	}
}

func TestAnInfoCarriesAKnownPullRequest(t *testing.T) {
	const url = "https://forge.example.test/acme/widget/pull/42"
	info := recordedInfo(t, state.Session{
		Name: "alpha", PullRequest: 42, PullRequestState: contracts.PullRequestOpen, PullRequestDraft: true, PullRequestURL: url,
		PullRequestChecks: contracts.ChecksFailed,
	})
	want := contracts.SessionPullRequest{Number: 42, State: contracts.PullRequestOpen, Draft: true, URL: url, Checks: contracts.ChecksFailed}
	if info.PullRequest != want {
		t.Fatalf("pull request = %+v, want %+v", info.PullRequest, want)
	}
	if !carriesKey(t, info, "PullRequest") {
		t.Fatal("the encoded info omits the pull request of its session")
	}
}

func TestAnInfoOmitsAPullRequestWhoseStateIsUnknown(t *testing.T) {
	info := recordedInfo(t, state.Session{Name: "alpha", PullRequest: 42})
	if info.PullRequest != (contracts.SessionPullRequest{}) {
		t.Fatalf("pull request = %+v, want none for an unknown state", info.PullRequest)
	}
	if carriesKey(t, info, "PullRequest") {
		t.Fatal("the encoded info carries a pull request whose state is unknown")
	}
}

func TestAnInfoShowsTheIssueOnlyOnceItIsRead(t *testing.T) {
	built := newRig(t, state.Session{Name: "alpha"}, state.Session{Name: "beta"})
	if _, err := built.store.ClaimIssue(claimedRepo, 9, "alpha"); err != nil {
		t.Fatal(err)
	}
	if got := infoOf(t, built.infos().All(t.Context()), "alpha").Issue; got != (contracts.SessionIssue{}) {
		t.Fatalf("issue before the read = %+v, want none", got)
	}
	for _, want := range []contracts.SessionIssue{{Number: 9}, {Number: 9, Checked: 2, Total: 3}} {
		if err := built.store.SetIssueTasks(claimedRepo, 9, want.Checked, want.Total); err != nil {
			t.Fatal(err)
		}
		if got := infoOf(t, built.infos().All(t.Context()), "alpha").Issue; got != want {
			t.Fatalf("issue = %+v, want %+v", got, want)
		}
	}
	if carriesKey(t, infoOf(t, built.infos().All(t.Context()), "beta"), "Issue") {
		t.Fatal("the encoded info carries an issue for a session that took none")
	}
}

func TestAnInfoCarriesTheContextItsModelHolds(t *testing.T) {
	built := newRig(
		t,
		state.Session{Name: "limited", Vendor: "otherkind"},
		state.Session{Name: "modelled", Vendor: "otherkind", ModelID: "otherkind-long"},
		state.Session{Name: "tuned", Vendor: "otherkind", CompactPercent: new(80)},
	)
	infos := built.infosWith(
		fixedCompaction{percent: 50, limits: map[string]int{"otherkind": 400_000}},
		func(session state.Session) int {
			if session.ModelID == "otherkind-long" {
				return 1_000_000
			}
			return 0
		},
	).All(t.Context())
	for _, want := range []struct {
		name            string
		window, percent int
	}{
		{name: "limited", window: 400_000, percent: 50},
		{name: "modelled", window: 1_000_000, percent: 50},
		{name: "tuned", window: 400_000, percent: 80},
	} {
		got := infoOf(t, infos, want.name)
		if got.ContextWindow != want.window || got.AutoCompactPercent != want.percent {
			t.Fatalf("%s = window %d at %d%%, want %d at %d%%", want.name, got.ContextWindow, got.AutoCompactPercent, want.window, want.percent)
		}
		if !carriesKey(t, got, "ContextWindow") {
			t.Fatalf("the encoded info of %s lacks its window", want.name)
		}
	}
}

func TestTheMessagesOfAnInfoAreThoseOfThePersonAndTheAgent(t *testing.T) {
	built := newRig(t, state.Session{Name: "lead"}, state.Session{Name: "silent"})
	built.said(
		t, "lead",
		transcripts.Entry{Ts: "2026-12-16T09:00:00Z", Role: "user", Text: "salut"},
		transcripts.Entry{Ts: "2026-12-16T09:00:05Z", Role: "assistant", Text: "bonjour"},
		transcripts.Entry{Ts: "2026-12-16T09:00:06Z", Role: "assistant"},
		transcripts.Entry{Ts: "2026-12-16T09:00:07Z", Role: "notice", Text: "avis"},
		transcripts.Entry{Ts: "2026-12-16T09:00:08Z", Role: "system", Text: "consigne"},
	)
	infos := built.infos().All(t.Context())
	if got := infoOf(t, infos, "lead").MessageCount; got == nil || *got != 2 {
		t.Fatalf("messages of lead = %v, want 2: neither the tool turn, the notice nor the system entry is a message", got)
	}
	if got := infoOf(t, infos, "silent").MessageCount; got != nil {
		t.Fatalf("messages of a session without transcript = %d, want unknown", *got)
	}
}

func TestTheMessagesOfAnInfoAreUnknownOnceItsBudgetIsSpentThenExact(t *testing.T) {
	const count = 1000
	built := newRig(t, state.Session{Name: "lead"})
	writeReplies(t, built.journal("lead"), count)
	if got := infoOf(t, built.infos().All(cancelled(t)), "lead").MessageCount; got != nil {
		t.Fatalf("messages = %d, want unknown once the budget is spent", *got)
	}
	if got := infoOf(t, built.infos().All(t.Context()), "lead").MessageCount; got == nil || *got != count {
		t.Fatalf("messages = %v, want %d", got, count)
	}
}

func TestInfosAndBoardGiveUpBranchReadsWithinTheirBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const count = 4
		sessions := make([]state.Session, 0, count)
		for idx := range count {
			name := fmt.Sprintf("s%d", idx)
			sessions = append(sessions, state.Session{Name: name, Worktree: "/wt/" + name})
		}
		built := newRig(t, sessions...)
		built.branches.hang = true
		for what, list := range map[string]func() int{
			"infos": func() int { return len(built.infos().All(t.Context())) },
			"board": func() int { return len(built.board(boardOf{}).Rows(t.Context())) },
		} {
			start := time.Now()
			if listed := list(); listed != count {
				t.Fatalf("%s lists %d sessions, want all %d", what, listed, count)
			}
			if elapsed := time.Since(start); elapsed > worktree.SessionsBranchBudget {
				t.Fatalf("%s took %s, want its branch reads bounded by %s", what, elapsed, worktree.SessionsBranchBudget)
			}
		}
	})
}

func TestScrollbackCarriesTheTurnOfALineWhenItIsRecorded(t *testing.T) {
	built := newRig(t)
	path := built.journal("lead")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"ts":"t","role":"user","text":"avant"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	built.said(t, "lead", transcripts.Entry{Ts: "t", Role: "assistant", Text: "ok", TurnID: "turn-7"})
	got := built.infos().Scrollback("lead")
	if len(got) != 2 {
		t.Fatalf("scrollback = %+v, want two lines", got)
	}
	if want := (gateway.ScrollbackLine{Role: "user", Text: "avant"}); got[0] != want {
		t.Fatalf("first line = %+v, want %+v", got[0], want)
	}
	if want := (gateway.ScrollbackLine{Role: "assistant", Text: "ok", TurnID: "turn-7"}); got[1] != want {
		t.Fatalf("second line = %+v, want %+v", got[1], want)
	}
	if lines := built.infos().Scrollback("ghost"); lines != nil {
		t.Fatalf("scrollback of a session that said nothing = %+v, want none", lines)
	}
}

func TestScrollbackShowsTheDisplayedTextAndTheNoticeOfAnInterruption(t *testing.T) {
	built := newRig(t)
	built.said(
		t, "lead",
		transcripts.Entry{Role: "assistant", Text: "old", TurnID: "t1"},
		transcripts.Entry{Role: "assistant", Text: "hello", Displayed: "hello\n\nnotice"},
		transcripts.Entry{Role: "notice", Kind: transcripts.KindTurnInterrupted, TurnID: "t2"},
	)
	lines := built.infos().Scrollback("lead")
	if len(lines) != 3 {
		t.Fatalf("scrollback = %+v, want three lines", lines)
	}
	if lines[0].Text != "old" || lines[0].Notice != nil || lines[1].Text != "hello\n\nnotice" {
		t.Fatalf("scrollback = %+v, want the recorded text, then the displayed one", lines)
	}
	interrupted := lines[2]
	if interrupted.Notice == nil || interrupted.Notice.Code != contracts.CodeTurnInterrupted || interrupted.Notice.Args != nil {
		t.Fatalf("interruption = %+v, want its code without arguments", interrupted.Notice)
	}
	if interrupted.Text != "" || interrupted.TurnID != "t2" {
		t.Fatalf("interruption = %+v, want no text and the turn t2", interrupted)
	}
}

func TestTheLastActivityIsWhenSomethingWasLastSaid(t *testing.T) {
	built := newRig(t)
	built.said(t, "lead", transcripts.Entry{Ts: firstReplyTs, Role: "assistant", Text: "ok"})
	built.said(t, "undated", transcripts.Entry{Ts: "t", Role: "assistant", Text: "ok"})
	if got := built.infos().LastActivity("lead"); got.Format(time.RFC3339) != firstReplyTs {
		t.Fatalf("last activity = %s, want %s", got, firstReplyTs)
	}
	for _, name := range []string{"undated", "ghost"} {
		if got := built.infos().LastActivity(name); !got.IsZero() {
			t.Fatalf("last activity of %s = %s, want the zero time", name, got)
		}
	}
}
