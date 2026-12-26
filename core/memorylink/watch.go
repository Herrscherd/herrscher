package memorylink

import (
	"context"
	"fmt"
	"maps"
	"net"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"

	contracts "github.com/Herrscherd/herrscher-contracts"
	transport "github.com/Herrscherd/herrscher-transport"
)

// AnnounceInterval is how often a plugin-host announces the memory it serves.
const AnnounceInterval = 2 * time.Second

const (
	announceMargin   = 500 * time.Millisecond
	announceLateness = time.Second
	goneAfter        = 3 * AnnounceInterval
)

var (
	errUnusableAnnouncement = localized.NewSentinel(clitext.HostFaultPluginAnnounceUnusable, "announcement lacks an instance id, a category or a host:port address")
	errAddrRefused          = localized.NewSentinel(clitext.HostFaultPluginAddrRefused, "announced address refused: without mTLS only loopback is dialed")
	errRivalMemories        = localized.NewSentinel(clitext.HostFaultRivalMemories, "two memories announce themselves at the same time")
)

type announcer struct {
	instance string
	addr     string
}

func (a announcer) String() string { return fmt.Sprintf("%q (%q)", a.instance, a.addr) }

func (a announcer) params() clitext.Params {
	return clitext.Params{clitext.ParamInstance: a.instance, clitext.ParamListen: a.addr}
}

func announcerOf(announcement transport.Announcement) announcer {
	return announcer{instance: announcement.InstanceID, addr: announcement.GrpcAddr}
}

type rivals struct {
	first, second announcer
}

type hearing struct {
	first, last time.Time
	reported    bool
}

func (h hearing) outlives(other hearing) bool {
	return h.last.Sub(other.first) > announceLateness
}

func (h hearing) goneBy(now time.Time) bool {
	return now.Sub(h.last) > goneAfter
}

type heardMemory struct {
	announced transport.Announcement
	since     time.Time
	clash     *rivals
}

type listening struct {
	speaker     announcer
	refusal     func() error
	start, stop func()
}

type servedMemory struct {
	speaker  announcer
	onSecond func(second announcer)
}

func (m heardMemory) found() bool { return !m.since.IsZero() }

type announcedMemories struct {
	admit      func(addr string) bool
	onRejected func(error)
	instance   string
	arrived    chan struct{}

	mu       sync.Mutex
	current  heardMemory
	hearings map[announcer]hearing
	served   *servedMemory
}

func newAnnouncedMemories(instance string, admit func(addr string) bool, onRejected func(error)) *announcedMemories {
	return &announcedMemories{
		admit:      admit,
		onRejected: onRejected,
		instance:   instance,
		arrived:    make(chan struct{}, 1),
		hearings:   make(map[announcer]hearing),
	}
}

func (w *announcedMemories) record(announcement transport.Announcement) {
	if err := w.check(announcement); err != nil {
		w.onRejected(err)
		return
	}
	if !w.awaits(announcement) {
		return
	}
	w.follow(announcement)
	select {
	case w.arrived <- struct{}{}:
	default:
	}
}

func (w *announcedMemories) awaits(announcement transport.Announcement) bool {
	return announcement.Category == contracts.CategoryMemory && (w.instance == "" || w.instance == announcement.InstanceID)
}

func (w *announcedMemories) follow(announcement transport.Announcement) {
	w.mu.Lock()
	defer w.mu.Unlock()
	now, speaker := time.Now(), announcerOf(announcement)
	if w.served != nil {
		w.forgetGone(now)
	}
	if speaker != announcerOf(w.current.announced) {
		w.current.since = now
	}
	w.current.announced = announcement
	spoken, known := w.hearings[speaker]
	if !known {
		spoken.first = now
	}
	spoken.last = now
	w.hearings[speaker] = spoken
	if w.current.clash == nil {
		w.current.clash = w.rivalsOf(speaker)
	}
	if w.served != nil {
		w.reportSecondMemories()
	}
}

func (w *announcedMemories) forgetGone(now time.Time) {
	maps.DeleteFunc(w.hearings, func(_ announcer, heard hearing) bool { return heard.goneBy(now) })
}

func (w *announcedMemories) rivalsNow(speaker announcer) *rivals {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.forgetGone(time.Now())
	return w.rivalsOf(speaker)
}

func (w *announcedMemories) reportSecondMemories() {
	served, alive := w.hearings[w.served.speaker]
	if !alive {
		return
	}
	for other, heard := range w.hearings {
		if other == w.served.speaker || heard.reported || !served.outlives(heard) || !heard.outlives(served) {
			continue
		}
		heard.reported = true
		w.hearings[other] = heard
		w.served.onSecond(other)
	}
}

func (w *announcedMemories) serve(speaker announcer, onSecond func(second announcer)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.served = &servedMemory{speaker: speaker, onSecond: onSecond}
}

func (w *announcedMemories) release() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.served = nil
}

func (w *announcedMemories) rivalsOf(speaker announcer) *rivals {
	spoken := w.hearings[speaker]
	for other, heard := range w.hearings {
		if other == speaker || !spoken.outlives(heard) || !heard.outlives(spoken) {
			continue
		}
		if heard.first.Before(spoken.first) {
			return &rivals{first: other, second: speaker}
		}
		return &rivals{first: speaker, second: other}
	}
	return nil
}

func (w *announcedMemories) check(announcement transport.Announcement) error {
	if announcement.InstanceID == "" || announcement.Category == "" {
		return errUnusableAnnouncement
	}
	host, port, err := net.SplitHostPort(announcement.GrpcAddr)
	if err != nil || host == "" || port == "" {
		return errUnusableAnnouncement
	}
	if !w.admit(announcement.GrpcAddr) {
		return errAddrRefused
	}
	return nil
}

func (w *announcedMemories) memory() heardMemory {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.current
}

func (r *Resolver) awaitMemory(ctx context.Context, watch *announcedMemories) (transport.Announcement, error) {
	for {
		heard := watch.memory()
		if heard.clash != nil {
			return transport.Announcement{}, r.rivalMemories(*heard.clash)
		}
		var settled <-chan time.Time
		if heard.found() {
			left := r.settle - time.Since(heard.since)
			if left <= 0 {
				return heard.announced, nil
			}
			settled = time.After(left)
		}
		select {
		case <-ctx.Done():
			if heard.found() {
				return transport.Announcement{}, r.messages.CausedFailure(i18n.English, ctx.Err(), clitext.RemoteTooLate, announcerOf(heard.announced).params())
			}
			return transport.Announcement{}, r.noMemory(ctx.Err())
		case <-settled:
		case <-watch.arrived:
		}
	}
}

func (r *Resolver) rivalMemories(clash rivals) error {
	return r.messages.Failure(i18n.English, errRivalMemories, clitext.RemoteRivalMemories, clitext.Params{
		clitext.ParamFirst:  clash.first.String(),
		clitext.ParamSecond: clash.second.String(),
	})
}

func (r *Resolver) noMemory(cause error) error {
	if r.instance == "" {
		return r.messages.CausedFailure(i18n.English, cause, clitext.RemoteNoRemote, nil)
	}
	return r.messages.CausedFailure(i18n.English, cause, clitext.RemoteNoInstance, clitext.Params{clitext.ParamInstance: r.instance})
}

func (r *Resolver) listenWhileServing(speaker announcer, watch *announcedMemories, stop func()) {
	if r.keepListening == nil {
		stop()
		return
	}
	if r.instance != "" {
		stop()
		r.keepListening(listening{speaker: speaker, refusal: func() error { return nil }, start: func() {}, stop: func() {}})
		return
	}
	r.keepListening(listening{
		speaker: speaker,
		refusal: func() error {
			if clash := watch.rivalsNow(speaker); clash != nil {
				return r.rivalMemories(*clash)
			}
			return nil
		},
		start: func() { watch.serve(speaker, func(second announcer) { r.warnSecondMemory(speaker, second) }) },
		stop: func() {
			watch.release()
			stop()
		},
	})
}

func (r *Resolver) warnSecondMemory(served, second announcer) {
	r.log.Warn("a second memory announces itself, the one that serves this daemon goes on: stop the one too many, or give each its own name with --instance and put the right one in HERRSCHER_MEMORY_INSTANCE",
		"serving", served.String(), "second", second.String())
}

func (r *Resolver) watchAnnouncements() (*announcedMemories, func(), error) {
	conn, err := ConnectNATS(r.natsURL())
	if err != nil {
		return nil, nil, err
	}
	watch := newAnnouncedMemories(r.instance, r.addrAllowed, r.warnRejectedAnnouncement)
	if _, err := transport.WatchAnnouncements(conn, r.announceKey, watch.record, r.warnRejectedAnnouncement); err != nil {
		conn.Close()
		return nil, nil, err
	}
	return watch, conn.Close, nil
}
