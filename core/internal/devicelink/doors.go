package devicelink

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"net"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
	"github.com/Herrscherd/herrscher/core/internal/tlspolicy"
)

// Store keeps the paired devices and the directory of the daemon's private keys.
type Store interface {
	ViewDevices(view func(*devices.Registry))
	UpdateDevices(now time.Time, update func(*devices.Registry) error) error
	PrivateDir() string
}

// Settings is what the configuration says of the ways a device may reach the daemon.
type Settings struct {
	Listen      string
	TailnetPort int
	Announce    bool
}

// Configured reports whether a device has a way to reach the daemon other than ssh.
func (s Settings) Configured() bool {
	return s.Listen != "" || s.TailnetPort != 0
}

// Plan is the checked settings with the tailnet addresses that they need.
type Plan struct {
	settings Settings
	hosts    []string
	tailnet  tailnetAddresses
	client   tailscale.Client
}

// Resolve checks the settings and looks up the addresses that the daemon has on its tailnet.
func Resolve(ctx context.Context, messages *clitext.Messages, settings Settings, client tailscale.Client) (Plan, error) {
	return resolveWithin(ctx, messages, settings, client, tailnetLookupTimeout)
}

func resolveWithin(ctx context.Context, messages *clitext.Messages, settings Settings, client tailscale.Client, lookupTimeout time.Duration) (Plan, error) {
	plan := Plan{settings: settings, client: client}
	if settings.Listen != "" {
		host, _, err := net.SplitHostPort(settings.Listen)
		if err != nil {
			return Plan{}, messages.CausedFailure(i18n.English, err, clitext.ServeDeviceListen, nil)
		}
		plan.hosts = append(plan.hosts, host)
	}
	if settings.TailnetPort != 0 {
		found, err := lookUpTailnet(ctx, client, lookupTimeout)
		if err != nil {
			return Plan{}, messages.CausedFailure(i18n.English, err, clitext.ServeDeviceTailscale, nil)
		}
		plan.tailnet = found
		plan.hosts = append(plan.hosts, found.hosts()...)
	}
	return plan, nil
}

func lookUpTailnet(ctx context.Context, client tailscale.Client, timeout time.Duration) (tailnetAddresses, error) {
	lookupCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	found, err := readTailnetAddresses(lookupCtx, client)
	if errors.Is(err, tailscale.ErrTimeout) {
		return tailnetAddresses{}, &tailscale.TimeoutError{After: timeout, Err: err}
	}
	return found, err
}

type door struct {
	kind    RouteKind
	socket  net.Listener
	tailnet *tailnetRoute
}

// Doors is the set of listeners by which paired devices reach the daemon.
type Doors struct {
	server    server
	doors     []door
	routes    Routes
	announcer *Announcer
}

// Open binds the listeners of the plan. Nothing is accepted before Serve.
func Open(ctx context.Context, messages *clitext.Messages, plan Plan, store Store, clock func() time.Time) (*Doors, error) {
	opened := &Doors{}
	if plan.settings.Configured() {
		loaded, err := loadServer(ctx, messages, store, clock, plan.hosts)
		if err != nil {
			return nil, err
		}
		opened.server = loaded
	}
	if err := opened.bind(ctx, messages, plan); err != nil {
		opened.Close()
		return nil, err
	}
	opened.routes = routesOf(opened.server.authority, opened.doors)
	opened.announcer = newAnnouncer(store, plan.settings.Announce, opened.directZone(), startMulticastAnnouncement)
	return opened, nil
}

func (d *Doors) bind(ctx context.Context, messages *clitext.Messages, plan Plan) error {
	if plan.settings.Listen != "" {
		socket, err := (&net.ListenConfig{}).Listen(ctx, "tcp", plan.settings.Listen)
		if err != nil {
			return messages.CausedFailure(i18n.English, err, clitext.ServeDeviceListen, nil)
		}
		d.doors = append(d.doors, door{kind: RouteDirect, socket: socket})
	}
	if plan.settings.TailnetPort != 0 {
		socket, err := bindTailnet(ctx, messages, plan.tailnet, plan.settings.TailnetPort)
		if err != nil {
			return err
		}
		d.doors = append(d.doors, door{kind: RouteTailscale, socket: socket, tailnet: &tailnetRoute{client: plan.client}})
	}
	return nil
}

func (d *Doors) directZone() announceZone {
	for _, opened := range d.doors {
		if opened.kind == RouteDirect {
			return directAnnouncement(opened.socket, d.server.authority)
		}
	}
	return nil
}

// Routes returns the ways a device may reach the daemon, best first.
func (d *Doors) Routes() Routes {
	return d.routes
}

// Announcer returns the announcement of the direct listener on the local network.
func (d *Doors) Announcer() *Announcer {
	return d.announcer
}

// Serve answers the devices until ctx ends. The channel closes once the last connection has been released.
func (d *Doors) Serve(ctx context.Context, channels Channels) <-chan struct{} {
	released := make(chan struct{})
	waits := make([]<-chan struct{}, 0, len(d.doors))
	for _, opened := range d.doors {
		waits = append(waits, d.server.listen(opened, d.routes, channels).serve(ctx))
	}
	go func() {
		defer close(released)
		for _, wait := range waits {
			<-wait
		}
	}()
	return released
}

// Close stops accepting devices.
func (d *Doors) Close() {
	for _, opened := range d.doors {
		obs.CloseRead(opened.socket)
	}
}

type server struct {
	authority   *devices.Authority
	certificate tls.Certificate
	store       Store
	clock       func() time.Time
	renewals    *renewalLimiter
}

func loadServer(ctx context.Context, messages *clitext.Messages, store Store, clock func() time.Time, hosts []string) (server, error) {
	authority, certificate, err := (&devices.AuthorityGate{}).LoadListener(ctx, store.PrivateDir(), clock(), rand.Reader, devices.EnrolledIn(store.ViewDevices), hosts)
	if err != nil {
		return server{}, messages.CausedFailure(i18n.English, err, clitext.ServeDeviceListen, nil)
	}
	return server{authority: authority, certificate: certificate, store: store, clock: clock, renewals: newRenewalLimiter()}, nil
}

func (s server) listen(opened door, served Routes, channels Channels) *listener {
	return &listener{
		socket:      tls.NewListener(opened.socket, serverTLSConfig(s.authority, s.certificate)),
		authority:   s.authority,
		store:       s.store,
		channels:    channels,
		clock:       s.clock,
		wireTimeout: wireTimeout,
		slots:       newPreAuthSlots(),
		budget:      newRefillBudget(pairingBurst, pairingRefillEvery),
		renewals:    s.renewals,
		tailnet:     opened.tailnet,
		served:      served,
	}
}

func serverTLSConfig(authority *devices.Authority, certificate tls.Certificate) *tls.Config {
	tlsConfig := tlspolicy.Herrscher()
	tlsConfig.Certificates = []tls.Certificate{certificate}
	tlsConfig.ClientAuth = tls.RequestClientCert
	tlsConfig.ClientCAs = authority.ClientPool()
	return tlsConfig
}
