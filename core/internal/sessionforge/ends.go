package sessionforge

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const heldEndLimit = 256

type heldEnds struct {
	mu    sync.Mutex
	names map[string]struct{}
}

func (h *heldEnds) hold(name string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, known := h.names[name]; !known && len(h.names) >= heldEndLimit {
		return false
	}
	if h.names == nil {
		h.names = make(map[string]struct{})
	}
	h.names[name] = struct{}{}
	return true
}

func (h *heldEnds) sorted() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Sorted(maps.Keys(h.names))
}

func (h *heldEnds) forget(name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.names, name)
}

func (d *Desk) record(name string, record forge.PullRequestRecord) error {
	if err := d.needs.Store.RefreshPullRequest(name, record); err != nil {
		return err
	}
	d.announceEnd(name, record)
	return nil
}

func (d *Desk) announceHeldEnd(ctx context.Context, name string) error {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	release, err := d.refreshes.acquire(ctx, name)
	if err != nil {
		return err
	}
	defer release()
	if sess, ok := d.needs.Store.ForgeSession(name); ok {
		return d.claimAndAnnounceEnd(name, sess.PullRequest)
	}
	return nil
}

func (d *Desk) announceEnd(name string, record forge.PullRequestRecord) {
	err := d.claimAndAnnounceEnd(name, record)
	if err == nil {
		return
	}
	if d.ends.hold(name) {
		slog.Warn("session pull request end not recorded, kept for the next round", "session", name, "err", err)
		return
	}
	slog.Warn("session pull request end not recorded and dropped, the held ends are full", "session", name, "limit", heldEndLimit, "err", err)
}

func (d *Desk) holdEnd(name string) {
	if !d.ends.hold(name) {
		slog.Warn("session pull request end dropped, the held ends are full", "session", name, "limit", heldEndLimit)
	}
}

func (d *Desk) claimAndAnnounceEnd(name string, record forge.PullRequestRecord) error {
	if !record.Ended() {
		return nil
	}
	if !d.needs.Announcer.Ready() {
		d.holdEnd(name)
		return nil
	}
	claimed, err := d.needs.Store.ClaimPullRequestEnd(name)
	if err != nil || !claimed {
		return err
	}
	d.needs.Announcer.Announce(name, endNotice(name, record))
	return nil
}

func endNotice(name string, record forge.PullRequestRecord) contracts.Notice {
	args := []contracts.Arg{
		contracts.Text(clitext.ParamName, termpaint.Escape(name).String()),
		contracts.Text(clitext.ParamNumber, strconv.Itoa(record.Number)),
	}
	if record.State != contracts.PullRequestMerged {
		return contracts.Notice{Code: contracts.CodeSessionPRClosed, Args: args}
	}
	if record.Title != "" {
		args = append(args, contracts.Text(clitext.ParamTitle, termpaint.Escape(record.Title).String()))
	}
	return contracts.Notice{Code: contracts.CodeSessionPRMerged, Args: args}
}
