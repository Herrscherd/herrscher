package host

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"

	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
)

const (
	tailnetWhoisTimeout    = 3 * time.Second
	tailnetStartupTimeout  = 5 * time.Second
	tailnetRecheckInterval = 30 * time.Second
)

type tailnetRoute struct {
	client       tailscale.Client
	recheckEvery time.Duration
}

func (r *tailnetRoute) recheckInterval() time.Duration {
	if r.recheckEvery > 0 {
		return r.recheckEvery
	}
	return tailnetRecheckInterval
}

type tailnetAddresses struct {
	IPs     []netip.Addr
	DNSName string
}

func readTailnetAddresses(ctx context.Context, client tailscale.Client) (tailnetAddresses, error) {
	self, err := client.Self(ctx)
	if err != nil {
		return tailnetAddresses{}, err
	}
	addresses, err := self.Addresses()
	if err != nil {
		return tailnetAddresses{}, err
	}
	return tailnetAddresses{IPs: addresses, DNSName: self.MagicDNSName()}, nil
}

func (a tailnetAddresses) hosts() []string {
	hosts := make([]string, 0, len(a.IPs)+1)
	for _, ip := range a.IPs {
		hosts = append(hosts, ip.String())
	}
	if a.DNSName != "" {
		hosts = append(hosts, a.DNSName)
	}
	return hosts
}

func listenTailnet(ctx context.Context, messages *clitext.Messages, server deviceServer, addresses tailnetAddresses, port int, client tailscale.Client) (*deviceListener, error) {
	listeners := make([]net.Listener, 0, len(addresses.IPs))
	for _, ip := range addresses.IPs {
		listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
		if err != nil {
			closeListeners(listeners)
			return nil, messages.CausedFailure(i18n.English, err, clitext.ServeDeviceTailscale, nil)
		}
		listeners = append(listeners, listener)
	}
	return server.listen(newMergedListener(listeners), &tailnetRoute{client: client}), nil
}

func (d *deviceListener) admitTailnet(ctx context.Context, raw net.Conn) (*devices.TailnetNode, bool) {
	if d.tailnet == nil {
		return nil, true
	}
	node, err := d.tailnet.identify(ctx, raw.RemoteAddr())
	if err != nil {
		slog.Info("tailnet connection refused", "err", err)
		return nil, false
	}
	return node, true
}

func (r *tailnetRoute) identify(ctx context.Context, remote net.Addr) (*devices.TailnetNode, error) {
	remoteAddr, err := netip.ParseAddrPort(remote.String())
	if err != nil {
		return nil, err
	}
	remoteAddr = netip.AddrPortFrom(remoteAddr.Addr().Unmap(), remoteAddr.Port())
	ctx, cancel := context.WithTimeout(ctx, tailnetWhoisTimeout)
	defer cancel()
	identity, err := r.client.WhoIs(ctx, remoteAddr)
	if err != nil {
		return nil, err
	}
	return &devices.TailnetNode{StableID: identity.StableID, Login: identity.Login}, nil
}

func (r *tailnetRoute) verifyPeer(ctx context.Context, remote net.Addr, node *devices.TailnetNode) error {
	current, err := r.identify(ctx, remote)
	if err != nil {
		return err
	}
	if current.StableID != node.StableID {
		return devices.ErrTailnetNodeMismatch
	}
	return nil
}

func closeListeners(listeners []net.Listener) {
	for _, listener := range listeners {
		obs.LogCleanup(listener.Close())
	}
}

type mergedListener struct {
	listeners []net.Listener
	accepted  chan net.Conn
	done      chan struct{}
	closing   sync.Once
}

func newMergedListener(listeners []net.Listener) *mergedListener {
	merged := &mergedListener{listeners: listeners, accepted: make(chan net.Conn), done: make(chan struct{})}
	for _, listener := range listeners {
		go merged.accept(listener)
	}
	return merged
}

func (m *mergedListener) accept(listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		select {
		case m.accepted <- conn:
		case <-m.done:
			obs.LogCleanup(conn.Close())
			return
		}
	}
}

func (m *mergedListener) Accept() (net.Conn, error) {
	select {
	case conn := <-m.accepted:
		return conn, nil
	case <-m.done:
		return nil, net.ErrClosed
	}
}

func (m *mergedListener) Close() error {
	var err error
	m.closing.Do(func() {
		close(m.done)
		for _, listener := range m.listeners {
			err = errors.Join(err, listener.Close())
		}
	})
	return err
}

func (m *mergedListener) Addr() net.Addr {
	return m.listeners[0].Addr()
}

func (m *mergedListener) addresses() []string {
	out := make([]string, 0, len(m.listeners))
	for _, listener := range m.listeners {
		out = append(out, listener.Addr().String())
	}
	return out
}

func boundAddresses(listener net.Listener) []string {
	if merged, ok := listener.(*mergedListener); ok {
		return merged.addresses()
	}
	return []string{announcedAddress(listener.Addr().String())}
}

func announcedAddress(bound string) string {
	host, port, err := net.SplitHostPort(bound)
	if err != nil {
		return bound
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		return net.JoinHostPort("", port)
	}
	return bound
}
