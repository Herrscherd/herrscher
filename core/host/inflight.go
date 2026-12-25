package host

import (
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"

	"github.com/Herrscherd/herrscher/core/internal/obs"
)

type inflight struct {
	mu    sync.Mutex
	count int
	zero  chan struct{}
}

func (f *inflight) Begin() func() {
	f.mu.Lock()
	if f.count == 0 {
		f.zero = make(chan struct{})
	}
	f.count++
	f.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(f.finish)
	}
}

func (f *inflight) finish() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.count--
	if f.count == 0 {
		close(f.zero)
	}
}

func (f *inflight) settled() <-chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.count == 0 {
		done := make(chan struct{})
		close(done)
		return done
	}
	return f.zero
}

func (f *inflight) pending() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.count
}

func (h *hub) awaitInFlight() {
	window, cancel := h.newGrace()
	defer cancel()
	if !h.awaitInFlightWithin(window, &h.relaunches, &h.acceptFails) {
		h.warnHubOverrun()
		return
	}
	h.flushWarningsWithin(window)
}

func (h *hub) awaitInFlightWithin(window teardownWindow, groups ...*inflight) bool {
	for _, group := range groups {
		if !window.finished(group.settled()) {
			return false
		}
	}
	return true
}

func (h *hub) flushWarningsWithin(window teardownWindow) {
	if !h.sink.Flush(window.finished) {
		h.warnHubOverrun()
	}
}

func (h *hub) warnHubOverrun() {
	if h.hubOverrunWarned.CompareAndSwap(false, true) {
		h.warnOverrun(clitext.WarnHubTeardownOverrun, h.teardownGrace)
	}
}

func (h *hub) warnCommandHandlerOverrun(budget time.Duration) {
	h.warnOverrun(clitext.WarnCommandHandlerOverrun, budget)
}

func (h *hub) warnOverrun(key clitext.Key, grace time.Duration) {
	lang := h.textLanguage()()
	params := map[string]any{clitext.ParamGrace: grace.String()}
	obs.LogCleanup(h.sink.Announce(h.messages.For(lang).Text(key, params)))
}
