package devicelink

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/openconn"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const (
	pairHold       = 30 * time.Second
	pollInterval   = 250 * time.Millisecond
	statusInterval = time.Second
)

// Identity is an authenticated device: which one it is, whom it acts as and the route it came by.
type Identity struct {
	Device    devices.DeviceID
	Principal authz.Principal
	Route     string
}

// Channels serves what an authenticated device may open on the daemon.
type Channels interface {
	ServeCommands(ctx context.Context, conn net.Conn, device Identity)
	MayWatchEvents(principal authz.Principal) bool
	AttachEvents(conn net.Conn, lost func()) (detach func(), finished <-chan struct{})
}

type listener struct {
	socket      net.Listener
	authority   *devices.Authority
	store       Store
	channels    Channels
	clock       func() time.Time
	wireTimeout time.Duration
	slots       preAuthSlots
	budget      *refillBudget
	renewals    *renewalLimiter
	tailnet     *tailnetRoute
	served      Routes
}

func (d *listener) serve(ctx context.Context) <-chan struct{} {
	released := make(chan struct{})
	accepting := make(chan struct{})
	var handlers sync.WaitGroup
	conns := openconn.NewSet()
	go func() {
		defer close(accepting)
		for {
			conn, err := d.socket.Accept()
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
		obs.CloseRead(d.socket)
		<-accepting
		conns.CloseAll()
		handlers.Wait()
		close(released)
	}()
	return released
}

func (d *listener) handle(ctx context.Context, raw net.Conn, release func()) {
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
	reader := bufio.NewReaderSize(conn, helloBytes)
	hello, err := readHello(reader)
	if err != nil {
		writeReply(conn, deviceReply{Reason: reasonMalformed})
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

func (d *listener) pair(ctx context.Context, conn net.Conn, hello deviceHello, node *devices.TailnetNode) {
	if !d.budget.take(d.clock()) {
		slog.Info("device pairing throttled")
		writeReply(conn, deviceReply{Reason: reasonBusy})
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
		writeReply(conn, deviceReply{Status: statusPending})
	case err != nil:
		d.refusePairing(conn, err)
	default:
		writeReply(conn, deviceReply{Status: statusIssued, Certificate: certificate, Authority: d.authority.AuthorityCertificate().Raw, Routes: d.served.Routes})
	}
}

func (d *listener) refusePairing(conn net.Conn, cause error) {
	slog.Info("device pairing refused", "reason", refusalReason(cause))
	writeReply(conn, deviceReply{Reason: reasonRefused})
}

func (d *listener) redeem(code devices.PairingCode, csr []byte, node *devices.TailnetNode) ([]byte, error) {
	now := d.clock()
	var certificate []byte
	err := d.store.UpdateDevices(now, func(registry *devices.Registry) error {
		issued, pairErr := registry.PairFrom(now, code, csr, node)
		certificate = issued
		return pairErr
	})
	return certificate, err
}

func (d *listener) awaitCertificate(ctx context.Context, code devices.PairingCode, csr []byte, node *devices.TailnetNode) ([]byte, error) {
	hold := time.NewTimer(pairHold)
	defer hold.Stop()
	poll := time.NewTicker(pollInterval)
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

func (d *listener) approved() bool {
	issued := false
	d.store.ViewDevices(func(registry *devices.Registry) {
		issued = registry.Pairing != nil && registry.Pairing.Issued != nil
	})
	return issued
}

func (d *listener) serveDevice(ctx context.Context, conn *tls.Conn, stream net.Conn, cert *x509.Certificate, hello deviceHello, release func(), node *devices.TailnetNode) {
	now := d.clock()
	verified, err := d.authority.VerifyClient(cert, now)
	if err != nil {
		d.refuse(conn, err)
		return
	}
	if hello.Channel == ChannelRenew {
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
	case ChannelCommand:
		writeReply(conn, deviceReply{Status: statusOpen})
		d.channels.ServeCommands(watchCtx, stream, Identity{Device: deviceID, Principal: principal, Route: devices.RouteOf(node)})
	case ChannelEvents:
		if !d.channels.MayWatchEvents(principal) {
			writeReply(conn, deviceReply{Reason: reasonForbidden})
			return
		}
		writeReply(conn, deviceReply{Status: statusOpen})
		detach, finished := d.channels.AttachEvents(stream, stopWatch)
		select {
		case <-watched:
		case <-finished:
		}
		detach()
		<-finished
	default:
		writeReply(conn, deviceReply{Reason: reasonChannel})
	}
}

func (d *listener) authenticate(verified devices.VerifiedClient, now time.Time, node *devices.TailnetNode) (devices.DeviceID, authz.Principal, error) {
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

func (d *listener) refuse(conn net.Conn, cause error) {
	reason := refusalReason(cause)
	slog.Info("device connection refused", "reason", reason)
	writeReply(conn, deviceReply{Reason: reason})
}

func (d *listener) renew(conn net.Conn, client devices.VerifiedClient, csr []byte, now time.Time, node *devices.TailnetNode) {
	deviceID, err := d.renewable(client, now, node)
	if err != nil {
		d.refuseRenewal(conn, err)
		return
	}
	if !d.renewals.take(deviceID, now) {
		slog.Info("device renewal throttled")
		writeReply(conn, deviceReply{Reason: reasonBusy})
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
	writeReply(conn, deviceReply{Status: statusIssued, Certificate: renewal.Certificate.Raw, Authority: d.authority.AuthorityCertificate().Raw})
}

func (d *listener) renewable(client devices.VerifiedClient, now time.Time, node *devices.TailnetNode) (devices.DeviceID, error) {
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

func (d *listener) refuseRenewal(conn net.Conn, cause error) {
	reason := refusalReason(cause)
	slog.Info("device renewal refused", "reason", reason)
	writeReply(conn, deviceReply{Reason: reason})
}

func (d *listener) signer() devices.Signer {
	return func(csr *x509.CertificateRequest, deviceID devices.DeviceID, signedAt, validUntil time.Time) (*x509.Certificate, error) {
		return d.authority.SignClientUntil(csr, deviceID, signedAt, validUntil, rand.Reader)
	}
}

func (d *listener) watchStatus(ctx context.Context, deviceID devices.DeviceID, serial string, conn net.Conn, remote net.Addr, node *devices.TailnetNode) <-chan struct{} {
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		ticker := time.NewTicker(statusInterval)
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

func (d *listener) activeDevice(deviceID devices.DeviceID, serial string) bool {
	active := false
	d.store.ViewDevices(func(registry *devices.Registry) {
		device, found := registry.Find(deviceID)
		active = found && device.StatusAt(d.clock()) == devices.StatusActive && device.Serial == serial
	})
	return active
}
