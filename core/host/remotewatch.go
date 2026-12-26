package host

import (
	"context"
	"net"
	"sync"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"

	contracts "github.com/Herrscherd/herrscher-contracts"
	transport "github.com/Herrscherd/herrscher-transport"
)

var (
	errUnusableAnnouncement = localized.NewSentinel(clitext.HostFaultPluginAnnounceUnusable, "announcement lacks an instance id, a category or a host:port address")
	errAddrRefused          = localized.NewSentinel(clitext.HostFaultPluginAddrRefused, "announced address refused: without mTLS only loopback is dialed")
)

type remoteWatch struct {
	admit      func(addr string) bool
	onRejected func(error)
	arrived    chan struct{}
	mu         sync.Mutex
	entries    map[string]transport.Announcement
}

func newRemoteWatch(admit func(addr string) bool, onRejected func(error)) *remoteWatch {
	return &remoteWatch{
		admit:      admit,
		onRejected: onRejected,
		arrived:    make(chan struct{}, 1),
		entries:    make(map[string]transport.Announcement),
	}
}

func (w *remoteWatch) record(announcement transport.Announcement) {
	if err := w.check(announcement); err != nil {
		w.onRejected(err)
		return
	}
	w.mu.Lock()
	w.entries[announcement.InstanceID] = announcement
	w.mu.Unlock()
	select {
	case w.arrived <- struct{}{}:
	default:
	}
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

func (w *remoteWatch) memory() (transport.Announcement, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, entry := range w.entries {
		if entry.Category == contracts.CategoryMemory {
			return entry, true
		}
	}
	return transport.Announcement{}, false
}

func awaitMemory(ctx context.Context, messages *clitext.Messages, watch *remoteWatch) (transport.Announcement, error) {
	for {
		if announced, found := watch.memory(); found {
			return announced, nil
		}
		select {
		case <-ctx.Done():
			return transport.Announcement{}, messages.CausedFailure(i18n.English, ctx.Err(), clitext.RemoteNoRemote, nil)
		case <-watch.arrived:
		}
	}
}

func (r *Resolver) watchAnnouncements() (*remoteWatch, func(), error) {
	conn, err := ConnectNATS(r.natsURL())
	if err != nil {
		return nil, nil, err
	}
	watch := newRemoteWatch(r.addrAllowed, r.warnRejectedAnnouncement)
	if _, err := transport.WatchAnnouncements(conn, r.announceKey, watch.record, r.warnRejectedAnnouncement); err != nil {
		conn.Close()
		return nil, nil, err
	}
	return watch, conn.Close, nil
}
