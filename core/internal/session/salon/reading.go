package salon

import (
	"context"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/readledger"
)

const (
	batchSize     = 100
	pollInterval  = 50 * time.Millisecond
	firstRetry    = time.Second
	longestRetry  = 30 * time.Second
	backoffFactor = 2

	keyChannel = "channel"
	keyErr     = "err"
	keyRetryIn = "retry_in"
)

type reading struct {
	needs     *Needs
	source    audience.Source
	ledger    *readledger.Ledger
	log       *slog.Logger
	last      string
	fromStart bool
}

func (l *Listener) read(parent context.Context, source audience.Source) context.CancelFunc {
	ctx, cancel := context.WithCancel(parent)
	salon := &reading{
		needs:  &l.needs,
		source: source,
		ledger: l.ledgerOf(source),
		log:    l.needs.Log.With(keyChannel, source.Channel),
	}
	go salon.run(ctx)
	return func() {
		salon.ledger.Retire()
		cancel()
	}
}

func (l *Listener) ledgerOf(source audience.Source) *readledger.Ledger {
	if !source.Pinned {
		return &readledger.Ledger{}
	}
	return readledger.New(
		l.needs.Cursors.Settled(source.Kind, source.Channel),
		l.needs.Held(source.Kind, source.Channel),
		func(cursor string, settled []string) {
			l.needs.Cursors.Keep(source.Kind, source.Channel, cursor, settled)
		},
	)
}

func (r *reading) run(ctx context.Context) {
	if r.source.Pinned && !r.resume(ctx) {
		return
	}
	r.ledger.Begin(r.last)
	delay := pollInterval
	for ctx.Err() == nil {
		messages, err := r.source.Reader.Read(ctx, r.source.Channel, batchSize, r.last)
		if err != nil {
			delay = min(backoffFactor*delay, longestRetry)
			r.log.Warn("poll read failed", keyErr, err, keyRetryIn, delay)
		} else {
			delay = pollInterval
			if !r.take(ctx, messages) {
				return
			}
		}
		if !r.pause(ctx, delay) {
			return
		}
	}
}

func (r *reading) resume(ctx context.Context) bool {
	if saved, found := r.needs.Cursors.Saved(r.source.Kind, r.source.Channel); found {
		r.last = saved
		r.fromStart = saved == ""
		return true
	}
	latest, found := r.latest(ctx)
	if !found {
		return false
	}
	r.last = latest
	r.needs.Cursors.Keep(r.source.Kind, r.source.Channel, latest, nil)
	return true
}

func (r *reading) latest(ctx context.Context) (string, bool) {
	for delay := firstRetry; ; delay = min(backoffFactor*delay, longestRetry) {
		messages, err := r.source.Reader.Read(ctx, r.source.Channel, 1, "")
		if err == nil {
			return lastID(messages), true
		}
		r.log.Warn("cursor init failed; retrying rather than replaying history", keyErr, err, keyRetryIn, delay)
		if !r.pause(ctx, delay) {
			return "", false
		}
	}
}

func lastID(messages []gateway.Message) string {
	if len(messages) == 0 {
		return ""
	}
	return messages[len(messages)-1].ID
}

func (r *reading) pause(ctx context.Context, delay time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-r.needs.After(delay):
		return true
	}
}

func (r *reading) take(ctx context.Context, messages []gateway.Message) bool {
	full := len(messages) == batchSize
	if r.fromStart && full {
		r.needs.Behind(r.source.Channel)
	}
	r.fromStart = false
	for index := range messages {
		if ctx.Err() != nil || !r.takeOne(ctx, &messages[index]) {
			return false
		}
	}
	if !full {
		r.ledger.CaughtUp()
	}
	return true
}

func (r *reading) takeOne(ctx context.Context, message *gateway.Message) bool {
	r.last = message.ID
	if message.AuthorBot {
		r.ledger.SettleBot(message.ID)
		return true
	}
	read := r.ledger.Read(message.ID)
	if read.Settled() {
		return true
	}
	return r.needs.Take(ctx, r.inbound(message), read) == nil
}

func (r *reading) inbound(message *gateway.Message) gateway.Inbound {
	return gateway.Inbound{
		Author:       message.AuthorName,
		AuthorID:     message.AuthorID,
		Text:         message.Content,
		Attachments:  message.Attachments,
		MessageID:    contracts.MessageID(message.ID),
		Conversation: contracts.Conversation{Gateway: r.source.Kind, ID: r.source.Channel},
	}
}
