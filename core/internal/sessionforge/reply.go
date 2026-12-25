package sessionforge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
)

// Reply answers a review thread of the pull request of the session name, and returns the number of
// that pull request.
func (d *Desk) Reply(ctx context.Context, name, threadID, body string) (int, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	subject, err := d.target(ctx, name, contracts.EffectWrite)
	if err != nil {
		return 0, err
	}
	if strings.TrimSpace(body) == "" {
		return 0, contracts.ErrEmptyComment
	}
	thread, err := contracts.NewThreadRef(subject.ref, strings.TrimSpace(threadID))
	if err != nil {
		return 0, err
	}
	if d.needs.Reviews == nil {
		return subject.ref.Number(), subject.forge.ReplyToThread(ctx, thread, body)
	}
	if err := d.replyExpected(ctx, subject, thread, body); err != nil {
		return 0, err
	}
	d.observeReview(ctx, subject.name, subject.forge, subject.ref)
	return subject.ref.Number(), nil
}

func (d *Desk) observeReview(ctx context.Context, name string, remote contracts.Forge, ref contracts.PullRequestRef) {
	if d.needs.Reviews != nil {
		d.needs.Reviews.Observe(ctx, name, remote, ref)
	}
}

func (d *Desk) replyExpected(ctx context.Context, subject target, thread contracts.ThreadRef, body string) error {
	entry, err := d.expectReply(ctx, subject, thread.ID(), body)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrReplyRefused, err)
	}
	if err := subject.forge.ReplyToThread(ctx, thread, body); err != nil {
		if refusedByForge(err) {
			d.forgetReply(subject, entry)
		}
		return err
	}
	return nil
}

func (d *Desk) expectReply(ctx context.Context, subject target, threadID, body string) (reviewloop.Pending, error) {
	connection, err := subject.forge.Connection(ctx)
	if err != nil {
		return reviewloop.Pending{}, err
	}
	if connection.Login == "" {
		return reviewloop.Pending{}, errReplyLoginUnknown
	}
	entry := reviewloop.Pending{Thread: threadID, Digest: reviewloop.Digest(body), Login: connection.Login}
	return d.needs.Reviews.Expect(subject.name, subject.ref.Number(), entry)
}

func (d *Desk) forgetReply(subject target, entry reviewloop.Pending) {
	if err := d.needs.Reviews.Forget(subject.name, subject.ref.Number(), entry); err != nil {
		slog.Warn("session reply not removed from pending after the failed publication", "session", subject.name, "err", err)
	}
}

func refusedByForge(err error) bool {
	if _, limited := errors.AsType[*contracts.ForgeRateLimitedError](err); limited {
		return true
	}
	refusals := [...]error{
		contracts.ErrForgeUnauthorized,
		contracts.ErrForgeForbidden,
		contracts.ErrForgeNotFound,
		contracts.ErrForgeWrongHost,
		contracts.ErrForgeNotConnected,
		contracts.ErrInvalidRef,
		contracts.ErrEmptyComment,
		contracts.ErrInvalidForgeLogin,
	}
	for _, refusal := range refusals {
		if errors.Is(err, refusal) {
			return true
		}
	}
	return false
}
