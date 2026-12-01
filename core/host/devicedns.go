package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/discovery"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/hashicorp/mdns"
)

const (
	dnssdCheckInterval  = time.Second
	dnssdFingerprintLen = 16
)

var (
	errAnnounceDisabled  = errors.New("the local network announcement is switched off by deviceAnnounce")
	errAnnounceNoDirect  = errors.New("no direct device listener runs to announce")
	errAnnounceNoAddress = errors.New("no address of the direct device listener can be announced")
	errAnnounceStart     = errors.New("the local network announcement could not start")
	errAnnounceStopped   = errors.New("the daemon is stopping and announces nothing more")
)

type pairingAnnouncer interface {
	Reconcile(now time.Time) error
}

type announceResponder interface {
	Shutdown() error
}

type announceStarter func(zone *mdns.MDNSService) (announceResponder, error)

type announceZone func() (*mdns.MDNSService, error)

type dnssdAnnouncer struct {
	mu      sync.Mutex
	store   *state.State
	enabled bool
	zone    announceZone
	start   announceStarter
	server  announceResponder
	failed  time.Time
	closed  bool
}

func newDNSSDAnnouncer(store *state.State, enabled bool, zone announceZone, start announceStarter) *dnssdAnnouncer {
	return &dnssdAnnouncer{store: store, enabled: enabled, zone: zone, start: start}
}

func (a *dnssdAnnouncer) Reconcile(now time.Time) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		a.stopLocked()
		return errAnnounceStopped
	}
	windowEnd, open := a.windowAt(now)
	if !open {
		a.stopLocked()
		return nil
	}
	if !a.enabled {
		a.stopLocked()
		return errAnnounceDisabled
	}
	if a.zone == nil {
		return errAnnounceNoDirect
	}
	if a.server != nil {
		return nil
	}
	if a.failed.Equal(windowEnd) {
		return errAnnounceStart
	}
	return a.openLocked(windowEnd)
}

func (a *dnssdAnnouncer) openLocked(windowEnd time.Time) error {
	zone, err := a.zone()
	if err == nil {
		a.server, err = a.start(zone)
	}
	if err != nil {
		a.failed = windowEnd
		slog.Warn("device announcement on the local network did not start", "err", err)
		return fmt.Errorf("%w: %w", errAnnounceStart, err)
	}
	slog.Info("device announcement on the local network started")
	return nil
}

func (a *dnssdAnnouncer) windowAt(now time.Time) (time.Time, bool) {
	var windowEnd time.Time
	var open bool
	a.store.ViewDevices(func(registry *devices.Registry) {
		windowEnd, open = pairingWindowEnd(registry, now)
	})
	return windowEnd, open
}

func pairingWindowEnd(registry *devices.Registry, now time.Time) (time.Time, bool) {
	if registry.Pairing == nil || !now.Before(registry.Pairing.ExpiresAt) {
		return time.Time{}, false
	}
	return registry.Pairing.ExpiresAt, true
}

func (a *dnssdAnnouncer) stopLocked() {
	if a.server == nil {
		return
	}
	if err := a.server.Shutdown(); err != nil {
		slog.Warn("device announcement on the local network did not stop cleanly", "err", err)
	}
	a.server = nil
	slog.Info("device announcement on the local network stopped")
}

func (a *dnssdAnnouncer) run(ctx context.Context) <-chan struct{} {
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(dnssdCheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				a.close()
				return
			case now := <-ticker.C:
				_ = a.Reconcile(now)
			}
		}
	}()
	return stopped
}

func (a *dnssdAnnouncer) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	a.stopLocked()
}

func directAnnouncement(listener *deviceListener) announceZone {
	if listener == nil {
		return nil
	}
	return func() (*mdns.MDNSService, error) {
		addr, ok := listener.listener.Addr().(*net.TCPAddr)
		if !ok {
			return nil, errAnnounceNoAddress
		}
		ips, err := announcedAddresses(addr.IP)
		if err != nil {
			return nil, err
		}
		return discovery.Announcement(announcedFingerprint(listener.authority), addr.Port, ips)
	}
}

func announcedFingerprint(authority *devices.Authority) string {
	return devices.KeyFingerprint(authority.AuthorityCertificate().RawSubjectPublicKeyInfo)[:dnssdFingerprintLen]
}

func announcedAddresses(bound net.IP) ([]net.IP, error) {
	if !bound.IsUnspecified() {
		return []net.IP{bound}, nil
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errAnnounceNoAddress, err)
	}
	var ips []net.IP
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP.IsLoopback() || ipNet.IP.IsLinkLocalUnicast() {
			continue
		}
		ips = append(ips, ipNet.IP)
	}
	if len(ips) == 0 {
		return nil, errAnnounceNoAddress
	}
	return ips, nil
}

func startMulticastAnnouncement(zone *mdns.MDNSService) (announceResponder, error) {
	server, err := mdns.NewServer(&mdns.Config{Zone: zone, Logger: log.New(io.Discard, "", 0)})
	if err != nil {
		return nil, err
	}
	return server, nil
}

func directListenerOf(listeners []*deviceListener) *deviceListener {
	for _, listener := range listeners {
		if listener.route == routeDirect {
			return listener
		}
	}
	return nil
}
