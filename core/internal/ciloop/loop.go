package ciloop

import (
	"context"
	"io"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/prwatch"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

// Sessions is what the loop reads and records of a session. ClaimCINudge replaces prev by next
// only when the session still holds prev and its recorded pull request head is head, and
// ReleaseCINudge puts prev back when the session still holds reserved.
type Sessions interface {
	CINudgeOf(session string) (Nudge, bool)
	ClaimCINudge(session string, prev, next Nudge, head string) (bool, error)
	ReleaseCINudge(session string, reserved, prev Nudge) error
}

// Needs is what a Loop works with. Seed hands a task to the live session and reports whether one
// took it, Notify posts a notice on the live session the same way, Red is told of each session
// asked to fix red checks, and Limit bounds one reading of the forge.
type Needs struct {
	Messages *clitext.Messages
	Language func(session string) i18n.Language
	Sessions Sessions
	Seed     func(session, task string) bool
	Notify   func(session string, notice contracts.Notice) bool
	Red      func(session string, pull forge.PullRequest, red Red)
	Entropy  io.Reader
	Limit    time.Duration
}

// Loop asks the agent of a session to fix the red checks of its pull request, once per head
// commit and at most MaxAttempts times per request.
type Loop struct {
	needs Needs
}

// New returns a loop that works with needs.
func New(needs Needs) *Loop {
	return &Loop{needs: needs}
}

// Observe reads the checks of pull through client and tells the named session what Decide wants
// it to know. A failed reading is logged and left to the next observation.
func (l *Loop) Observe(ctx context.Context, session string, client forge.Forge, pull forge.PullRequest) {
	stored, ok := l.needs.Sessions.CINudgeOf(session)
	if !ok {
		return
	}
	turn := exchange{session: session, client: client, pull: pull, stored: stored, base: stored}
	if turn.base.Number != pull.Ref.Number() {
		turn.base = Nudge{Number: pull.Ref.Number()}
	}
	reported := turn.base.Head == pull.HeadSHA.String()
	checks, unlocated := l.readChecks(ctx, turn, reported)
	if unlocated && !reported {
		l.announceUnlocated(turn)
		return
	}
	switch Decide(Snapshot{State: pull.State, Draft: pull.Draft, Checks: checks, Attempts: Attempts(turn.base.Attempts), Reported: reported}) {
	case ActionFix:
		l.fix(ctx, turn)
	case ActionStop:
		l.announce(turn, clitext.SessionCIStop, clitext.Params{
			clitext.ParamNumber: pull.Ref.Number(),
			clitext.ParamMax:    int(MaxAttempts),
		})
	case ActionWait, ActionIdle, ActionHuman:
	}
}

type exchange struct {
	session string
	client  forge.Forge
	pull    forge.PullRequest
	stored  Nudge
	base    Nudge
}

func (e exchange) reserved(attempts int) Nudge {
	return Nudge{Number: e.pull.Ref.Number(), Attempts: attempts, Head: e.pull.HeadSHA.String()}
}

func (l *Loop) readChecks(ctx context.Context, turn exchange, reported bool) (contracts.ChecksState, bool) {
	if reported || prwatch.Ended(turn.pull.State) || turn.pull.Draft {
		return contracts.ChecksUnknown, false
	}
	return l.checksState(ctx, turn)
}

func (l *Loop) fix(ctx context.Context, turn exchange) {
	ctx, cancel := context.WithTimeout(ctx, l.needs.Limit)
	defer cancel()
	failure, err := findRedCheck(ctx, turn.client, turn.pull)
	if err != nil {
		slog.Warn("session pull request checks not read", "session", turn.session, "err", err)
		return
	}
	if !failure.found {
		l.announceUnlocated(turn)
		return
	}
	attempt := turn.base.Attempts + 1
	text, err := l.nudgeText(turn, failure, attempt)
	if err != nil {
		slog.Error("session ci nudge not rendered", "session", turn.session, "err", err)
		return
	}
	if l.deliver(turn, turn.reserved(attempt), text) {
		l.needs.Red(turn.session, turn.pull, failure.report())
	}
}

func (l *Loop) nudgeText(turn exchange, failure redCheck, attempt int) (string, error) {
	lang := l.needs.Language(turn.session)
	logText := failure.log
	if logText == "" {
		stand, err := l.needs.Messages.Text(lang, clitext.SessionCINoLog, nil)
		if err != nil {
			return "", err
		}
		logText = stand
	}
	block, err := NewBlock(l.needs.Entropy, termpaint.Escape(failure.check.Name).String(), termpaint.Escape(failure.check.URL).String(), logText)
	if err != nil {
		return "", err
	}
	return l.needs.Messages.Text(lang, clitext.SessionCINudge, clitext.Params{
		clitext.ParamNumber:  turn.pull.Ref.Number(),
		clitext.ParamAttempt: attempt,
		clitext.ParamMax:     int(MaxAttempts),
		clitext.ParamTag:     block.Tag,
		clitext.ParamLog:     block.Body,
	})
}

func (l *Loop) announceUnlocated(turn exchange) {
	l.announce(turn, clitext.SessionCIUnlocated, clitext.Params{clitext.ParamNumber: turn.pull.Ref.Number()})
}

func (l *Loop) announce(turn exchange, key clitext.Key, params clitext.Params) {
	text, err := l.needs.Messages.Text(l.needs.Language(turn.session), key, params)
	if err != nil {
		slog.Error("session ci message not rendered", "session", turn.session, "err", err)
		return
	}
	l.deliver(turn, turn.reserved(turn.base.Attempts), text)
}

func (l *Loop) deliver(turn exchange, reserved Nudge, text string) bool {
	claimed, err := l.needs.Sessions.ClaimCINudge(turn.session, turn.stored, reserved, turn.pull.HeadSHA.String())
	if err != nil {
		slog.Error("session ci message not recorded, nothing sent", "session", turn.session, "err", err)
		return false
	}
	if !claimed {
		return false
	}
	if l.needs.Seed(turn.session, text) {
		return true
	}
	slog.Warn("session ci message not delivered, no live session", "session", turn.session)
	if err := l.needs.Sessions.ReleaseCINudge(turn.session, reserved, turn.stored); err != nil {
		l.refundFailed(turn.session, reserved, err)
	}
	return false
}

func (l *Loop) refundFailed(session string, reserved Nudge, err error) {
	slog.Error("session ci attempt not returned", "session", session, "err", err)
	lang := l.needs.Language(session)
	detail, textErr := l.needs.Messages.Text(lang, clitext.SessionCIRefundFailed, clitext.Params{
		clitext.ParamNumber:  reserved.Number,
		clitext.ParamAttempt: reserved.Attempts,
	})
	if textErr != nil {
		slog.Error("session ci refund notice not rendered", "session", session, "err", textErr)
		return
	}
	notice := contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", detail+l.needs.Messages.CauseDetail(lang, err))}}
	if !l.needs.Notify(session, notice) {
		slog.Warn("session ci attempt notice not sent, no live session", "session", session)
	}
}
