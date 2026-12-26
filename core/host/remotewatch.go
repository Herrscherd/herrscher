package host

import (
	"context"
	"fmt"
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

func announcerOf(announcement transport.Announcement) announcer {
	return announcer{instance: announcement.InstanceID, addr: announcement.GrpcAddr}
}

type rivals struct {
	first, second announcer
}

type hearing struct {
	first, last time.Time
}

func (h hearing) outlives(other hearing) bool {
	return h.last.Sub(other.first) > announceLateness
}

type heardMemory struct {
	announced transport.Announcement
	since     time.Time
	clash     *rivals
}

func (m heardMemory) found() bool { return !m.since.IsZero() }

type remoteWatch struct {
	admit      func(addr string) bool
	onRejected func(error)
	instance   string
	arrived    chan struct{}

	mu       sync.Mutex
	current  heardMemory
	hearings map[announcer]hearing
}

func newRemoteWatch(instance string, admit func(addr string) bool, onRejected func(error)) *remoteWatch {
	return &remoteWatch{
		admit:      admit,
		onRejected: onRejected,
		instance:   instance,
		arrived:    make(chan struct{}, 1),
		hearings:   make(map[announcer]hearing),
	}
}

func (w *remoteWatch) record(announcement transport.Announcement) {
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

func (w *remoteWatch) awaits(announcement transport.Announcement) bool {
	return announcement.Category == contracts.CategoryMemory && (w.instance == "" || w.instance == announcement.InstanceID)
}

func (w *remoteWatch) follow(announcement transport.Announcement) {
	w.mu.Lock()
	defer w.mu.Unlock()
	now, speaker := time.Now(), announcerOf(announcement)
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
}

func (w *remoteWatch) rivalsOf(speaker announcer) *rivals {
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

func (w *remoteWatch) check(announcement transport.Announcement) error {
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

func (w *remoteWatch) memory() heardMemory {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.current
}

func (r *Resolver) awaitMemory(ctx context.Context, watch *remoteWatch) (transport.Announcement, error) {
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

func (r *Resolver) watchAnnouncements() (*remoteWatch, func(), error) {
	conn, err := ConnectNATS(r.natsURL())
	if err != nil {
		return nil, nil, err
	}
	watch := newRemoteWatch(r.instance, r.addrAllowed, r.warnRejectedAnnouncement)
	if _, err := transport.WatchAnnouncements(conn, r.announceKey, watch.record, r.warnRejectedAnnouncement); err != nil {
		conn.Close()
		return nil, nil, err
	}
	return watch, conn.Close, nil
}
