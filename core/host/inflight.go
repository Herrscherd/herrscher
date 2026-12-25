package host

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/service"

	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	persistWriteGrace = service.StopPersistGrace
	teardownLateShare = 3
)

func newPersistWrites(onOverrun func(grace time.Duration)) *inflight.Writes {
	return inflight.NewWrites(persistWriteGrace, onOverrun)
}

func ignoreOverrun(time.Duration) {}

func (h *hub) teardownBudget() time.Duration {
	return h.teardownGrace - h.teardownGrace/teardownLateShare
}

func (h *hub) newGrace() (inflight.Window, context.CancelFunc) {
	return inflight.NewWindow(h.teardownBudget(), h.teardownGrace)
}

func (h *hub) awaitInFlight() {
	window, cancel := h.newGrace()
	defer cancel()
	if !window.Settled(&h.relaunches, &h.acceptFails) {
		h.warnHubOverrun()
		return
	}
	h.flushWarningsWithin(window)
}

func (h *hub) flushWarningsWithin(window inflight.Window) {
	if !h.sink.Flush(window.Finished) {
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

func (h *hub) warnPersistOverrun(grace time.Duration) {
	h.warnOverrun(clitext.WarnPersistOverrun, grace)
}

func (h *hub) appendTranscript(session string, entry state.TranscriptEntry) error {
	return h.appendTranscriptWith(h.persists, session, entry)
}

func (h *hub) appendTranscriptWith(persists *inflight.Writes, session string, entry state.TranscriptEntry) error {
	end := persists.Begin()
	defer end()
	return state.AppendTranscript(h.st.Log(), state.TranscriptPath(h.partDir, session), entry)
}
