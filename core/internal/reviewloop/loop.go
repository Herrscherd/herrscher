package reviewloop

import (
	"context"
	"log/slog"
	"maps"
	"time"

	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/localized"
)

const storeAttempts = 5

var (
	errPositionBusy = localized.NewSentinel(clitext.SessionPRReplyNotRecorded, "the review position of the session kept changing")
	errNoSession    = localized.NewSentinel(clitext.SessionPRReplyNotRecorded, "no session holds this review position")
)

// Sessions is what the loop reads and records of a session. CompareAndSetReviewPosition replaces
// prev by next only when the session still holds prev, and reports whether it did.
type Sessions interface {
	ReviewPositionOf(session string) (Position, bool)
	CompareAndSetReviewPosition(session string, prev, next Position) (bool, error)
}

// Needs is what a Loop works with. Seed hands a task to the live session and reports whether one
// took it, Trust says whose comments are handed over in full, and Limit bounds one reading of
// the forge.
type Needs struct {
	Messages *clitext.Messages
	Language func(session string) i18n.Language
	Sessions Sessions
	Seed     func(session, task string) bool
	Trust    Trust
	Now      func() time.Time
	Limit    time.Duration
}

// Loop hands the new review comments of a session's pull request to its agent, each one once,
// and knows the replies the session posted from those of others.
type Loop struct {
	needs    Needs
	observed keyedLocks
}

// New returns a loop that works with needs.
func New(needs Needs) *Loop {
	return &Loop{needs: needs}
}

// Expect records that the named session is about to post entry on its pull request number, and
// returns the entry as recorded, dated now.
func (l *Loop) Expect(session string, number int, entry Pending) (Pending, error) {
	recorded := entry
	err := l.update(session, func(stored Position) Position {
		view := stored.ForRequest(number)
		recorded.PostedAt = l.needs.Now()
		return Position{
			Number:  number,
			Marks:   view.Marks,
			Own:     view.Own,
			Pending: Expect(view.Pending, recorded, recorded.PostedAt),
		}
	})
	if err != nil {
		return Pending{}, err
	}
	return recorded, nil
}

// Forget drops an entry recorded by Expect whose publication the forge refused.
func (l *Loop) Forget(session string, number int, entry Pending) error {
	return l.update(session, func(stored Position) Position {
		view := stored.ForRequest(number)
		return Position{
			Number:  number,
			Marks:   view.Marks,
			Own:     view.Own,
			Pending: Forget(view.Pending, entry),
		}
	})
}

// Observe reads the review threads of ref through client and hands the unseen comments to the
// named session. The position moves only once a live session took them, so an undelivered
// comment is handed over by a later observation.
func (l *Loop) Observe(ctx context.Context, session string, client contractsforge.Forge, ref contractsforge.PullRequestRef) {
	unlock := l.observed.lock(observationKey(session, ref.Number()))
	defer unlock()
	stored, ok := l.needs.Sessions.ReviewPositionOf(session)
	if !ok {
		return
	}
	threads, err := l.threads(ctx, client, ref)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("session pull request review threads not read", "session", session, "err", err)
		}
		return
	}
	batch := l.plan(threads, stored, ref.Number())
	if len(batch.Items) > 0 && !l.deliver(session, ref.Number(), batch) {
		slog.Warn("session review message not delivered, no live session", "session", session)
		return
	}
	if err := l.update(session, l.commit(threads, ref.Number(), batch)); err != nil {
		slog.Warn("session review position not recorded after delivery, the threads may be handed over again", "session", session, "err", err)
	}
}

func (l *Loop) update(session string, edit func(stored Position) Position) error {
	for range storeAttempts {
		stored, ok := l.needs.Sessions.ReviewPositionOf(session)
		if !ok {
			return errNoSession
		}
		next := edit(stored)
		if next.Equal(stored) {
			return nil
		}
		claimed, err := l.needs.Sessions.CompareAndSetReviewPosition(session, stored, next)
		if err != nil {
			return err
		}
		if claimed {
			return nil
		}
	}
	return errPositionBusy
}

func (l *Loop) plan(threads []contractsforge.ReviewThread, stored Position, number int) Batch {
	view := stored.ForRequest(number)
	own, _ := Settle(threads, view.Own, view.Pending, l.needs.Now())
	return Plan(threads, view.Marks, own, l.needs.Trust)
}

func (l *Loop) commit(threads []contractsforge.ReviewThread, number int, batch Batch) func(Position) Position {
	return func(stored Position) Position {
		view := stored.ForRequest(number)
		own, pending := Settle(threads, view.Own, view.Pending, l.needs.Now())
		marks := maps.Clone(view.Marks)
		if marks == nil {
			marks = make(map[string]Mark, len(batch.Marks))
		}
		maps.Copy(marks, batch.Marks)
		return Position{Number: number, Marks: marks, Own: own, Pending: pending}
	}
}

func (l *Loop) threads(ctx context.Context, client contractsforge.Forge, ref contractsforge.PullRequestRef) ([]contractsforge.ReviewThread, error) {
	ctx, cancel := context.WithTimeout(ctx, l.needs.Limit)
	defer cancel()
	return forge.CollectPages(ctx, func(ctx context.Context, page contractsforge.PageRequest) (contractsforge.Page[contractsforge.ReviewThread], error) {
		return client.ReviewThreads(ctx, ref, page)
	})
}

func (l *Loop) deliver(session string, number int, batch Batch) bool {
	text, err := l.needs.Messages.Text(l.needs.Language(session), clitext.SessionPRReviewNudge, clitext.Params{
		clitext.ParamNumber: number,
		clitext.ParamCount:  len(batch.Items),
		clitext.ParamData:   Render(batch.Items),
	})
	if err != nil {
		slog.Error("session review message not rendered", "session", session, "err", err)
		return false
	}
	return l.needs.Seed(session, text)
}
