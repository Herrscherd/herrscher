package host

import (
	"context"
	"errors"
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

const announceMargin = 500 * time.Millisecond

var (
	errUnusableAnnouncement = localized.NewSentinel(clitext.HostFaultPluginAnnounceUnusable, "announcement lacks an instance id, a category or a host:port address")
	errAddrRefused          = localized.NewSentinel(clitext.HostFaultPluginAddrRefused, "announced address refused: without mTLS only loopback is dialed")
	errRivalMemories        = errors.New("two memories announce themselves")
)

type announcer struct {
	instance string
	addr     string
}

func (a announcer) String() string { return a.instance + " (" + a.addr + ")" }

func announcerOf(announcement transport.Announcement) announcer {
	return announcer{instance: announcement.InstanceID, addr: announcement.GrpcAddr}
}

type rivals struct {
	first, second announcer
}

type remoteWatch struct {
	admit      func(addr string) bool
	onRejected func(error)
	instance   string
	arrived    chan struct{}

	mu         sync.Mutex
	latest     transport.Announcement
	superseded map[announcer]struct{}
	clash      *rivals
}

func newRemoteWatch(instance string, admit func(addr string) bool, onRejected func(error)) *remoteWatch {
	return &remoteWatch{
		admit:      admit,
		onRejected: onRejected,
		instance:   instance,
		arrived:    make(chan struct{}, 1),
		superseded: make(map[announcer]struct{}),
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
	speaker, previous := announcerOf(announcement), announcerOf(w.latest)
	if previous != speaker && previous != (announcer{}) {
		w.superseded[previous] = struct{}{}
		if _, stillAlive := w.superseded[speaker]; stillAlive && w.clash == nil {
			w.clash = &rivals{first: speaker, second: previous}
		}
	}
	w.latest = announcement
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

func (w *remoteWatch) memory() (announced transport.Announcement, found bool, clash *rivals) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.latest, w.latest.InstanceID != "", w.clash
}

func (r *Resolver) awaitMemory(ctx context.Context, watch *remoteWatch) (transport.Announcement, error) {
	var settled <-chan time.Time
	for {
		announced, found, clash := watch.memory()
		if clash != nil {
			return transport.Announcement{}, r.rivalMemories(*clash)
		}
		if found && settled == nil {
			settled = time.After(r.settle)
		}
		select {
		case <-ctx.Done():
			return transport.Announcement{}, r.noMemory(ctx.Err())
		case <-settled:
			return announced, nil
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
