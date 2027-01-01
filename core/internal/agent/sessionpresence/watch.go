// Package sessionpresence refreshes the bot of each agent whose text shows the session running for it, when that text changes.
package sessionpresence

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/pulse"
)

const (
	passEvery  = 5 * time.Second
	retryEvery = time.Minute
)

// Voice is one bot that shows a session, with the text the host composed for it.
type Voice struct {
	Agent string
	Kind  string
	Text  string
}

// Needs are the ports of a Watch: the bots to follow, the refresh of one bot, the clock and the bound of one refresh.
type Needs struct {
	Followed func() []Voice
	Refresh  func(ctx context.Context, agentName, kind string) error
	Now      func() time.Time
	Wait     time.Duration
	Log      *slog.Logger
}

// Watch refreshes a bot when the text it shows changes, and retries a failed refresh at most once a minute.
type Watch struct {
	needs    Needs
	memories map[key]memory
}

type key struct {
	agent string
	kind  string
}

type memory struct {
	shown    string
	failing  bool
	failedAt time.Time
}

// New returns a watch that follows the bots of needs.
func New(needs Needs) *Watch {
	if needs.Now == nil {
		needs.Now = time.Now
	}
	if needs.Log == nil {
		needs.Log = slog.Default()
	}
	return &Watch{needs: needs, memories: make(map[key]memory)}
}

// Run makes a pass at once, then one every five seconds until ctx ends.
func (w *Watch) Run(ctx context.Context) {
	w.Round(ctx)
	pulse.Every(ctx, passEvery, w.Round)
}

// Round looks at each followed bot once and refreshes those whose text changed.
func (w *Watch) Round(ctx context.Context) {
	voices := w.needs.Followed()
	w.forgetAbsent(voices)
	for index := range voices {
		if ctx.Err() != nil {
			return
		}
		w.follow(ctx, &voices[index])
	}
}

func (w *Watch) forgetAbsent(voices []Voice) {
	listed := make(map[key]bool, len(voices))
	for index := range voices {
		listed[key{agent: voices[index].Agent, kind: voices[index].Kind}] = true
	}
	for bot := range w.memories {
		if !listed[bot] {
			delete(w.memories, bot)
		}
	}
}

func (w *Watch) follow(ctx context.Context, voice *Voice) {
	bot := key{agent: voice.Agent, kind: voice.Kind}
	last, known := w.memories[bot]
	if known && !last.failing && last.shown == voice.Text {
		return
	}
	now := w.needs.Now()
	if known && last.failing && now.Sub(last.failedAt) < retryEvery {
		return
	}
	err := w.refresh(ctx, voice)
	if err == nil || errors.Is(err, gateway.ErrNoOwnBot) {
		w.memories[bot] = memory{shown: voice.Text}
		return
	}
	if !last.failing {
		w.needs.Log.Warn("bot presence not refreshed", "agent", voice.Agent, "gateway", voice.Kind, "err", err)
	}
	w.memories[bot] = memory{shown: last.shown, failing: true, failedAt: now}
}

func (w *Watch) refresh(ctx context.Context, voice *Voice) error {
	bounded, cancel := context.WithTimeout(ctx, w.needs.Wait)
	defer cancel()
	return w.needs.Refresh(bounded, voice.Agent, voice.Kind)
}
