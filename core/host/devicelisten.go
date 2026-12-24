package host

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log/slog"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/openconn"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
	"github.com/Herrscherd/herrscher/core/internal/tlspolicy"
)

const (
	devicePairHold       = 30 * time.Second
	devicePollInterval   = 250 * time.Millisecond
	deviceStatusInterval = time.Second
	maxPreAuthConns      = 16
	pairingBurst         = 10
	pairingRefillEvery   = 6 * time.Second
	renewalDeviceBurst   = 3
	renewalDeviceRefill  = 10 * time.Minute
	renewalGuardBurst    = 30
	renewalGuardRefill   = time.Minute
)

type deviceListener struct {
	listener    net.Listener
	authority   *devices.Authority
	store       *state.State
	hub         *hub
	clock       func() time.Time
	wireTimeout time.Duration
	slots       preAuthSlots
	budget      *refillBudget
	renewals    *renewalLimiter
	tailnet     *tailnetRoute
	route       routeKind
	bound       []string
	served      servedRoutes
}

type deviceServer struct {
	authority   *devices.Authority
	certificate tls.Certificate
	store       *state.State
	clock       func() time.Time
	renewals    *renewalLimiter
}

type preAuthSlots chan struct{}

func newPreAuthSlots() preAuthSlots {
	return make(preAuthSlots, maxPreAuthConns)
}

func (s preAuthSlots) take() (func(), bool) {
	select {
	case s <- struct{}{}:
	default:
		return nil, false
	}
	var once sync.Once
	return func() { once.Do(func() { <-s }) }, true
}

type refillBudget struct {
	mu     sync.Mutex
	tokens float64
	last   time.Time
	burst  int
	every  time.Duration
}

func newRefillBudget(burst int, every time.Duration) *refillBudget {
	return &refillBudget{tokens: float64(burst), burst: burst, every: every}
}

func (b *refillBudget) take(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill(now)
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (b *refillBudget) available(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill(now)
	return b.tokens >= 1
}

func (b *refillBudget) fullAt(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill(now)
	return b.tokens >= float64(b.burst)
}

func (b *refillBudget) refill(now time.Time) {
	elapsed := max(now.Sub(b.last), 0)
	b.tokens = min(float64(b.burst), b.tokens+elapsed.Seconds()/b.every.Seconds())
	b.last = now
}

type renewalLimiter struct {
	mu      sync.Mutex
	guard   *refillBudget
	devices map[devices.DeviceID]*refillBudget
}

func newRenewalLimiter() *renewalLimiter {
	return &renewalLimiter{
		guard:   newRefillBudget(renewalGuardBurst, renewalGuardRefill),
		devices: make(map[devices.DeviceID]*refillBudget),
	}
}

func (l *renewalLimiter) take(deviceID devices.DeviceID, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.forgetFull(now)
	budget, tracked := l.devices[deviceID]
	if !tracked {
		budget = newRefillBudget(renewalDeviceBurst, renewalDeviceRefill)
	}
	if !budget.available(now) || !l.guard.available(now) {
		return false
	}
	budget.take(now)
	l.guard.take(now)
	l.devices[deviceID] = budget
	return true
}

func (l *renewalLimiter) forgetFull(now time.Time) {
	for deviceID, budget := range l.devices {
		if budget.fullAt(now) {
			delete(l.devices, deviceID)
		}
	}
}

func openDeviceListener(ctx context.Context, messages *clitext.Messages, address string, store *state.State, clock func() time.Time) (*deviceListener, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.ServeDeviceListen, nil)
	}
	server, err := loadDeviceServer(ctx, messages, store, clock, []string{host})
	if err != nil {
		return nil, err
	}
	return listenLocal(ctx, messages, server, address)
}

func loadDeviceServer(ctx context.Context, messages *clitext.Messages, store *state.State, clock func() time.Time, hosts []string) (deviceServer, error) {
	authority, certificate, err := (&devices.AuthorityGate{}).LoadListener(ctx, store.PrivateDir(), clock(), rand.Reader, enrolledDevices(store), hosts)
	if err != nil {
		return deviceServer{}, messages.CausedFailure(i18n.English, err, clitext.ServeDeviceListen, nil)
	}
	return deviceServer{authority: authority, certificate: certificate, store: store, clock: clock, renewals: newRenewalLimiter()}, nil
}

func listenLocal(ctx context.Context, messages *clitext.Messages, server deviceServer, address string) (*deviceListener, error) {
	tcp, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
	if err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.ServeDeviceListen, nil)
	}
	return server.listen(tcp, nil), nil
}

func (s deviceServer) listen(listener net.Listener, tailnet *tailnetRoute) *deviceListener {
	route := routeDirect
	if tailnet != nil {
		route = routeTailscale
	}
	return &deviceListener{
		route:       route,
		bound:       boundAddresses(listener),
		listener:    tls.NewListener(listener, deviceTLSConfig(s.authority, s.certificate)),
		authority:   s.authority,
		store:       s.store,
		clock:       s.clock,
		wireTimeout: deviceWireTimeout,
		slots:       newPreAuthSlots(),
		budget:      newRefillBudget(pairingBurst, pairingRefillEvery),
		renewals:    s.renewals,
		tailnet:     tailnet,
	}
}

func deviceListenConfigured(messages *clitext.Messages) func() (bool, error) {
	return func() (bool, error) {
		cfg, err := loadHubConfig(messages, "")
		if err != nil {
			return false, err
		}
		return cfg.DeviceListen != "" || cfg.DeviceTailscale.Port != 0, nil
	}
}

type deviceRoutes struct {
	hosts   []string
	tailnet *tailnetAddresses
}

func resolveDeviceRoutes(ctx context.Context, messages *clitext.Messages, cfg config.Config, client tailscale.Client, lookupTimeout time.Duration) (deviceRoutes, error) {
	var routes deviceRoutes
	if cfg.DeviceListen != "" {
		host, _, err := net.SplitHostPort(cfg.DeviceListen)
		if err != nil {
			return deviceRoutes{}, messages.CausedFailure(i18n.English, err, clitext.ServeDeviceListen, nil)
		}
		routes.hosts = append(routes.hosts, host)
	}
	if cfg.DeviceTailscale.Port != 0 {
		lookupCtx, cancel := context.WithTimeout(ctx, lookupTimeout)
		found, err := readTailnetAddresses(lookupCtx, client)
		cancel()
		if errors.Is(err, tailscale.ErrTimeout) {
			err = &tailscale.TimeoutError{After: lookupTimeout, Err: err}
		}
		if err != nil {
			return deviceRoutes{}, messages.CausedFailure(i18n.English, err, clitext.ServeDeviceTailscale, nil)
		}
		routes.tailnet = &found
		routes.hosts = append(routes.hosts, found.hosts()...)
	}
	return routes, nil
}

func listenOnDeviceRoutes(ctx context.Context, messages *clitext.Messages, cfg config.Config, store *state.State, routes deviceRoutes, client tailscale.Client) ([]*deviceListener, error) {
	if len(routes.hosts) == 0 {
		return nil, nil
	}
	server, err := loadDeviceServer(ctx, messages, store, time.Now, routes.hosts)
	if err != nil {
		return nil, err
	}
	var listeners []*deviceListener
	if cfg.DeviceListen != "" {
		local, listenErr := listenLocal(ctx, messages, server, cfg.DeviceListen)
		if listenErr != nil {
			return nil, listenErr
		}
		listeners = append(listeners, local)
	}
	if routes.tailnet != nil {
		tailnet, listenErr := listenTailnet(ctx, messages, server, *routes.tailnet, cfg.DeviceTailscale.Port, client)
		if listenErr != nil {
			closeDeviceListeners(listeners)
			return nil, listenErr
		}
		listeners = append(listeners, tailnet)
	}
	return listeners, nil
}

func enrolledDevices(store *state.State) bool {
	enrolled := false
	store.ViewDevices(func(registry *devices.Registry) {
		enrolled = registry.Enrolled()
	})
	return enrolled
}

func deviceTLSConfig(authority *devices.Authority, certificate tls.Certificate) *tls.Config {
	tlsConfig := tlspolicy.Herrscher()
	tlsConfig.Certificates = []tls.Certificate{certificate}
	tlsConfig.ClientAuth = tls.RequestClientCert
	tlsConfig.ClientCAs = authority.ClientPool()
	return tlsConfig
}

func serveDevices(ctx context.Context, listener *deviceListener, hubCore *hub) <-chan struct{} {
	if listener == nil {
		released := make(chan struct{})
		close(released)
		return released
	}
	return listener.serve(ctx, hubCore)
}

func serveDeviceListeners(ctx context.Context, listeners []*deviceListener, hubCore *hub) <-chan struct{} {
	released := make(chan struct{})
	waits := make([]<-chan struct{}, 0, len(listeners))
	for _, listener := range listeners {
		waits = append(waits, serveDevices(ctx, listener, hubCore))
	}
	go func() {
		for _, wait := range waits {
			<-wait
		}
		close(released)
	}()
	return released
}

func closeDeviceListeners(listeners []*deviceListener) {
	for _, listener := range listeners {
		obs.CloseRead(listener.listener)
	}
}

func (d *deviceListener) serve(ctx context.Context, hubCore *hub) <-chan struct{} {
	d.hub = hubCore
	released := make(chan struct{})
	accepting := make(chan struct{})
	var handlers sync.WaitGroup
	conns := openconn.NewSet()
	go func() {
		defer close(accepting)
		for {
			conn, err := d.listener.Accept()
			if err != nil {
				return
			}
			release, admitted := d.slots.take()
			if !admitted {
				obs.LogCleanup(conn.Close())
				continue
			}
			conns.Add(conn)
			handlers.Add(1)
			go func() {
				defer handlers.Done()
				defer conns.Remove(conn)
				d.handle(ctx, conn, release)
			}()
		}
	}()
	go func() {
		<-ctx.Done()
		obs.CloseRead(d.listener)
		<-accepting
		conns.CloseAll()
		handlers.Wait()
		close(released)
	}()
	return released
}

func (d *deviceListener) handle(ctx context.Context, raw net.Conn, release func()) {
	defer obs.CloseRead(raw)
	defer release()
	node, admitted := d.admitTailnet(ctx, raw)
	if !admitted {
		return
	}
	conn, isTLS := raw.(*tls.Conn)
	if !isTLS {
		return
	}
	obs.LogCleanup(conn.SetDeadline(time.Now().Add(d.wireTimeout)))
	if err := conn.HandshakeContext(ctx); err != nil {
		slog.Debug("device handshake failed", "err", err)
		return
	}
	reader := bufio.NewReaderSize(conn, deviceHelloBytes)
	hello, err := readDeviceHello(reader)
	if err != nil {
		writeDeviceReply(conn, deviceReply{Reason: reasonMalformed})
		return
	}
	obs.LogCleanup(conn.SetDeadline(time.Time{}))
	peers := conn.ConnectionState().PeerCertificates
	if len(peers) == 0 {
		d.pair(ctx, conn, hello, node)
		return
	}
	d.serveDevice(ctx, conn, bufferedConn{Conn: conn, reader: reader}, peers[0], hello, release, node)
}

func (d *deviceListener) pair(ctx context.Context, conn net.Conn, hello deviceHello, node *devices.TailnetNode) {
	if !d.budget.take(d.clock()) {
		slog.Info("device pairing throttled")
		writeDeviceReply(conn, deviceReply{Reason: reasonBusy})
		return
	}
	code, err := devices.ParsePairingCode(hello.Code)
	if err != nil {
		d.refusePairing(conn, err)
		return
	}
	certificate, err := d.redeem(code, hello.CSR, node)
	if errors.Is(err, devices.ErrAwaitingApproval) {
		certificate, err = d.awaitCertificate(ctx, code, hello.CSR, node)
	}
	switch {
	case errors.Is(err, devices.ErrAwaitingApproval):
		writeDeviceReply(conn, deviceReply{Status: deviceStatusPending})
	case err != nil:
		d.refusePairing(conn, err)
	default:
		writeDeviceReply(conn, deviceReply{Status: deviceStatusIssued, Certificate: certificate, Authority: d.authority.AuthorityCertificate().Raw, Routes: d.served.Routes})
	}
}

func (d *deviceListener) servedRoute() servedRoute {
	return newServedRoute(d.route, slices.Clone(d.bound))
}

func (d *deviceListener) announce(routes servedRoutes) {
	d.served = routes
}

func (d *deviceListener) refusePairing(conn net.Conn, cause error) {
	slog.Info("device pairing refused", "reason", refusalReason(cause))
	writeDeviceReply(conn, deviceReply{Reason: reasonRefused})
}

func (d *deviceListener) redeem(code devices.PairingCode, csr []byte, node *devices.TailnetNode) ([]byte, error) {
	now := d.clock()
	var certificate []byte
	err := d.store.UpdateDevices(now, func(registry *devices.Registry) error {
		issued, pairErr := registry.PairFrom(now, code, csr, node)
		certificate = issued
		return pairErr
	})
	return certificate, err
}

func (d *deviceListener) awaitCertificate(ctx context.Context, code devices.PairingCode, csr []byte, node *devices.TailnetNode) ([]byte, error) {
	hold := time.NewTimer(devicePairHold)
	defer hold.Stop()
	poll := time.NewTicker(devicePollInterval)
	defer poll.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-hold.C:
			return nil, devices.ErrAwaitingApproval
		case <-poll.C:
			if !d.approved() {
				continue
			}
			certificate, err := d.redeem(code, csr, node)
			if !errors.Is(err, devices.ErrAwaitingApproval) {
				return certificate, err
			}
		}
	}
}

func (d *deviceListener) approved() bool {
	issued := false
	d.store.ViewDevices(func(registry *devices.Registry) {
		issued = registry.Pairing != nil && registry.Pairing.Issued != nil
	})
	return issued
}

func (d *deviceListener) serveDevice(ctx context.Context, conn *tls.Conn, stream net.Conn, cert *x509.Certificate, hello deviceHello, release func(), node *devices.TailnetNode) {
	now := d.clock()
	verified, err := d.authority.VerifyClient(cert, now)
	if err != nil {
		d.refuse(conn, err)
		return
	}
	if hello.Channel == DeviceChannelRenew {
		d.renew(conn, verified, hello.CSR, now, node)
		return
	}
	deviceID, principal, err := d.authenticate(verified, now, node)
	if err != nil {
		d.refuse(conn, err)
		return
	}
	release()
	watchCtx, stopWatch := context.WithCancel(ctx)
	watched := d.watchStatus(watchCtx, deviceID, devices.SerialOf(cert), stream, conn.RemoteAddr(), node)
	defer func() {
		stopWatch()
		<-watched
	}()
	switch hello.Channel {
	case DeviceChannelCommand:
		writeDeviceReply(conn, deviceReply{Status: deviceStatusOpen})
		handleCommandConn(watchCtx, stream, d.hub.deviceCommands(deviceIdentity{id: deviceID, principal: principal, route: deviceRoute(node)}), defaultCommandReadTimeout)
	case DeviceChannelEvents:
		if !d.hub.mayWatchEvents(d.hub.identified(principal)) {
			writeDeviceReply(conn, deviceReply{Reason: reasonForbidden})
			return
		}
		writeDeviceReply(conn, deviceReply{Status: deviceStatusOpen})
		detach, finished := d.hub.eventSocket.attach(stream, stopWatch)
		select {
		case <-watched:
		case <-finished:
		}
		detach()
		<-finished
	default:
		writeDeviceReply(conn, deviceReply{Reason: reasonChannel})
	}
}

func (d *deviceListener) authenticate(verified devices.VerifiedClient, now time.Time, node *devices.TailnetNode) (devices.DeviceID, authz.Principal, error) {
	var deviceID devices.DeviceID
	var principal authz.Principal
	var authErr error
	d.store.ViewDevices(func(registry *devices.Registry) {
		deviceID, principal, authErr = registry.Authenticate(verified, now)
		if authErr == nil && node != nil {
			authErr = registry.CheckTailnetNode(deviceID, node.StableID)
		}
	})
	if authErr != nil {
		return devices.DeviceID{}, authz.Principal{}, authErr
	}
	if err := d.store.UpdateDevices(now, func(reg *devices.Registry) error { return reg.Seen(deviceID, now) }); err != nil {
		return devices.DeviceID{}, authz.Principal{}, err
	}
	return deviceID, principal, nil
}

func (d *deviceListener) refuse(conn net.Conn, cause error) {
	reason := refusalReason(cause)
	slog.Info("device connection refused", "reason", reason)
	writeDeviceReply(conn, deviceReply{Reason: reason})
}

func (d *deviceListener) renew(conn net.Conn, client devices.VerifiedClient, csr []byte, now time.Time, node *devices.TailnetNode) {
	deviceID, err := d.renewable(client, now, node)
	if err != nil {
		d.refuseRenewal(conn, err)
		return
	}
	if !d.renewals.take(deviceID, now) {
		slog.Info("device renewal throttled")
		writeDeviceReply(conn, deviceReply{Reason: reasonBusy})
		return
	}
	var renewal devices.Renewal
	err = d.store.UpdateDevices(now, func(registry *devices.Registry) error {
		issued, renewErr := registry.Renew(now, client, csr, d.signer())
		renewal = issued
		return renewErr
	})
	if err != nil {
		d.refuseRenewal(conn, err)
		return
	}
	slog.Info("device certificate renewed", "device", renewal.Device.String(), "expires", renewal.Certificate.NotAfter.Format(time.RFC3339))
	writeDeviceReply(conn, deviceReply{Status: deviceStatusIssued, Certificate: renewal.Certificate.Raw, Authority: d.authority.AuthorityCertificate().Raw})
}

func (d *deviceListener) renewable(client devices.VerifiedClient, now time.Time, node *devices.TailnetNode) (devices.DeviceID, error) {
	var deviceID devices.DeviceID
	var err error
	d.store.ViewDevices(func(registry *devices.Registry) {
		deviceID, err = registry.RenewalAllowed(now, client)
		if err == nil && node != nil {
			err = registry.CheckTailnetNode(deviceID, node.StableID)
		}
	})
	return deviceID, err
}

func (d *deviceListener) refuseRenewal(conn net.Conn, cause error) {
	reason := refusalReason(cause)
	slog.Info("device renewal refused", "reason", reason)
	writeDeviceReply(conn, deviceReply{Reason: reason})
}

func (d *deviceListener) signer() devices.Signer {
	return func(csr *x509.CertificateRequest, deviceID devices.DeviceID, signedAt, validUntil time.Time) (*x509.Certificate, error) {
		return d.authority.SignClientUntil(csr, deviceID, signedAt, validUntil, rand.Reader)
	}
}

func (d *deviceListener) watchStatus(ctx context.Context, deviceID devices.DeviceID, serial string, conn net.Conn, remote net.Addr, node *devices.TailnetNode) <-chan struct{} {
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		ticker := time.NewTicker(deviceStatusInterval)
		defer ticker.Stop()
		var peerCheck <-chan time.Time
		if node != nil {
			peerTicker := time.NewTicker(d.tailnet.recheckInterval())
			defer peerTicker.Stop()
			peerCheck = peerTicker.C
		}
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !d.activeDevice(deviceID, serial) {
					obs.CloseRead(conn)
					return
				}
			case <-peerCheck:
				if err := d.tailnet.verifyPeer(ctx, remote, node); err != nil {
					slog.Info("tailnet connection closed", "err", err)
					obs.CloseRead(conn)
					return
				}
			}
		}
	}()
	return finished
}

func (d *deviceListener) activeDevice(deviceID devices.DeviceID, serial string) bool {
	active := false
	d.store.ViewDevices(func(registry *devices.Registry) {
		device, found := registry.Find(deviceID)
		active = found && device.StatusAt(d.clock()) == devices.StatusActive && device.Serial == serial
	})
	return active
}
