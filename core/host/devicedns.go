package host

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/hashicorp/mdns"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/discovery"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	dnssdCheckInterval     = time.Second
	dnssdFingerprintLen    = 16
	tailnetFirstOctet      = 100
	tailnetSecondOctetMask = 0xc0
	tailnetSecondOctetBits = 0x40
	tailnetIPv6Prefix      = "\xfd\x7a\x11\x5c\xa1\xe0"
)

var (
	errAnnounceDisabled  = localized.NewSentinel(clitext.HostFaultAnnounceDisabled, "the local network announcement is switched off by deviceAnnounce")
	errAnnounceNoDirect  = localized.NewSentinel(clitext.HostFaultAnnounceNoDirect, "no direct device listener runs to announce")
	errAnnounceNoAddress = localized.NewSentinel(clitext.HostFaultAnnounceNoAddress, "no address of the direct device listener can be announced")
	errAnnounceStart     = localized.NewSentinel(clitext.HostFaultAnnounceStart, "the local network announcement could not start")
	errAnnounceStopped   = localized.NewSentinel(clitext.HostFaultAnnounceStopped, "the daemon is stopping and announces nothing more")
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

func newAnnouncer(store *state.State, cfg config.Config, listeners []*deviceListener, start announceStarter) *dnssdAnnouncer {
	return newDNSSDAnnouncer(store, cfg.DeviceAnnounceEnabled(), directAnnouncement(directListenerOf(listeners)), start)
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
				if err := a.Reconcile(now); err != nil {
					slog.Debug("device announcement checked", "err", err)
				}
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
	return announceableAddresses(addrs)
}

func announceableAddresses(addrs []net.Addr) ([]net.IP, error) {
	var ips []net.IP
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if ok && announceable(ipNet.IP) {
			ips = append(ips, ipNet.IP)
		}
	}
	if len(ips) == 0 {
		return nil, errAnnounceNoAddress
	}
	return ips, nil
}

func announceable(address net.IP) bool {
	return !address.IsLoopback() && !address.IsLinkLocalUnicast() && !isTailnet(address)
}

func isTailnet(address net.IP) bool {
	if ipv4 := address.To4(); ipv4 != nil {
		return ipv4[0] == tailnetFirstOctet && ipv4[1]&tailnetSecondOctetMask == tailnetSecondOctetBits
	}
	return len(address) == net.IPv6len && string(address[:len(tailnetIPv6Prefix)]) == tailnetIPv6Prefix
}

func startMulticastAnnouncement(zone *mdns.MDNSService) (announceResponder, error) {
	server, err := mdns.NewServer(&mdns.Config{
		Zone:   zone,
		Logger: slog.NewLogLogger(slog.Default().Handler(), slog.LevelWarn),
	})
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
