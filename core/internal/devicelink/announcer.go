package devicelink

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/hashicorp/mdns"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/discovery"
	"github.com/Herrscherd/herrscher/core/internal/devices"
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
	// ErrAnnounceDisabled reports that the configuration switches the local network announcement off.
	ErrAnnounceDisabled = localized.NewSentinel(clitext.HostFaultAnnounceDisabled, "the local network announcement is switched off by deviceAnnounce")
	// ErrAnnounceNoDirect reports that no direct device listener runs, so there is nothing to announce.
	ErrAnnounceNoDirect = localized.NewSentinel(clitext.HostFaultAnnounceNoDirect, "no direct device listener runs to announce")
	// ErrAnnounceNoAddress reports that the direct device listener has no address the local network can reach.
	ErrAnnounceNoAddress = localized.NewSentinel(clitext.HostFaultAnnounceNoAddress, "no address of the direct device listener can be announced")
	// ErrAnnounceStart reports that the announcement failed to start for the open pairing window.
	ErrAnnounceStart = localized.NewSentinel(clitext.HostFaultAnnounceStart, "the local network announcement could not start")
	// ErrAnnounceStopped reports that the daemon is stopping.
	ErrAnnounceStopped = localized.NewSentinel(clitext.HostFaultAnnounceStopped, "the daemon is stopping and announces nothing more")
)

type announceResponder interface {
	Shutdown() error
}

type announceStarter func(zone *mdns.MDNSService) (announceResponder, error)

type announceZone func() (*mdns.MDNSService, error)

// Announcer tells the local network about the daemon while a pairing window is open.
type Announcer struct {
	mu      sync.Mutex
	store   Store
	enabled bool
	zone    announceZone
	start   announceStarter
	server  announceResponder
	failed  time.Time
	closed  bool
}

func newAnnouncer(store Store, enabled bool, zone announceZone, start announceStarter) *Announcer {
	return &Announcer{store: store, enabled: enabled, zone: zone, start: start}
}

// Reconcile starts or stops the announcement so that it follows the pairing window at now.
func (a *Announcer) Reconcile(now time.Time) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		a.stopLocked()
		return ErrAnnounceStopped
	}
	windowEnd, open := a.windowAt(now)
	if !open {
		a.stopLocked()
		return nil
	}
	if !a.enabled {
		a.stopLocked()
		return ErrAnnounceDisabled
	}
	if a.zone == nil {
		return ErrAnnounceNoDirect
	}
	if a.server != nil {
		return nil
	}
	if a.failed.Equal(windowEnd) {
		return ErrAnnounceStart
	}
	return a.openLocked(windowEnd)
}

func (a *Announcer) setZone(zone announceZone) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.zone = zone
	a.failed = time.Time{}
	a.stopLocked()
}

func (a *Announcer) openLocked(windowEnd time.Time) error {
	zone, err := a.zone()
	if err == nil {
		a.server, err = a.start(zone)
	}
	if err != nil {
		a.failed = windowEnd
		slog.Warn("device announcement on the local network did not start", "err", err)
		return fmt.Errorf("%w: %w", ErrAnnounceStart, err)
	}
	slog.Info("device announcement on the local network started")
	return nil
}

func (a *Announcer) windowAt(now time.Time) (time.Time, bool) {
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

func (a *Announcer) stopLocked() {
	if a.server == nil {
		return
	}
	if err := a.server.Shutdown(); err != nil {
		slog.Warn("device announcement on the local network did not stop cleanly", "err", err)
	}
	a.server = nil
	slog.Info("device announcement on the local network stopped")
}

// Run follows the pairing window until ctx ends. The channel closes once nothing is announced any more.
func (a *Announcer) Run(ctx context.Context) <-chan struct{} {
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

func (a *Announcer) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	a.stopLocked()
}

func directAnnouncement(socket net.Listener, authority *devices.Authority) announceZone {
	return func() (*mdns.MDNSService, error) {
		addr, ok := socket.Addr().(*net.TCPAddr)
		if !ok {
			return nil, ErrAnnounceNoAddress
		}
		ips, err := announcedAddresses(addr.IP)
		if err != nil {
			return nil, err
		}
		return discovery.Announcement(announcedFingerprint(authority), addr.Port, ips)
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
		return nil, fmt.Errorf("%w: %w", ErrAnnounceNoAddress, err)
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
		return nil, ErrAnnounceNoAddress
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
