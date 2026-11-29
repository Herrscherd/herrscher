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
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	devicePairHold       = 30 * time.Second
	devicePollInterval   = 250 * time.Millisecond
	deviceStatusInterval = time.Second
)

type deviceListener struct {
	listener  net.Listener
	authority *devices.Authority
	store     *state.State
	hub       *hub
	clock     func() time.Time
}

func openDeviceListener(ctx context.Context, messages *hostMessages, address string, store *state.State, clock func() time.Time) (*deviceListener, error) {
	enrolled := len(store.DeviceRegistry().Devices) > 0
	authority, err := (&devices.AuthorityGate{}).LoadOrCreate(ctx, store.PrivateDir(), clock(), rand.Reader, enrolled)
	if err != nil {
		return nil, wrapHost(messages, err, "serve.device_listen", nil)
	}
	tcp, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
	if err != nil {
		return nil, wrapHost(messages, err, "serve.device_listen", nil)
	}
	return &deviceListener{
		listener:  tls.NewListener(tcp, deviceTLSConfig(authority)),
		authority: authority,
		store:     store,
		clock:     clock,
	}, nil
}

func deviceTLSConfig(authority *devices.Authority) *tls.Config {
	return &tls.Config{
		Certificates: []tls.Certificate{authority.ServerCertificate()},
		ClientAuth:   tls.VerifyClientCertIfGiven,
		ClientCAs:    authority.ClientPool(),
		MinVersion:   tls.VersionTLS13,
	}
}

func serveHubEndpoints(ctx context.Context, messages *hostMessages, layout runtimedir.Layout, instID string, hubCore *hub, store *state.State, address string) (<-chan struct{}, <-chan struct{}, error) {
	var listener *deviceListener
	if address != "" {
		opened, err := openDeviceListener(ctx, messages, address, store, time.Now)
		if err != nil {
			return nil, nil, err
		}
		listener = opened
	}
	sockets, err := serveHubSockets(ctx, layout, instID, hubCore)
	if err != nil {
		closeDeviceListener(listener)
		return nil, nil, err
	}
	return sockets, serveDevices(ctx, listener, hubCore), nil
}

func closeDeviceListener(listener *deviceListener) {
	if listener != nil {
		closeRead(listener.listener)
	}
}

func serveDevices(ctx context.Context, listener *deviceListener, hubCore *hub) <-chan struct{} {
	if listener == nil {
		released := make(chan struct{})
		close(released)
		return released
	}
	return listener.serve(ctx, hubCore)
}

func (d *deviceListener) serve(ctx context.Context, hubCore *hub) <-chan struct{} {
	d.hub = hubCore
	released := make(chan struct{})
	accepting := make(chan struct{})
	var handlers sync.WaitGroup
	conns := newOpenConns()
	go func() {
		defer close(accepting)
		for {
			conn, err := d.listener.Accept()
			if err != nil {
				return
			}
			conns.add(conn)
			handlers.Add(1)
			go func() {
				defer handlers.Done()
				defer conns.remove(conn)
				d.handle(ctx, conn)
			}()
		}
	}()
	go func() {
		<-ctx.Done()
		closeRead(d.listener)
		<-accepting
		conns.closeAll()
		handlers.Wait()
		close(released)
	}()
	return released
}

func (d *deviceListener) handle(ctx context.Context, raw net.Conn) {
	defer closeRead(raw)
	conn, isTLS := raw.(*tls.Conn)
	if !isTLS {
		return
	}
	logCleanup(conn.SetDeadline(time.Now().Add(deviceWireTimeout)))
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
	logCleanup(conn.SetDeadline(time.Time{}))
	peers := conn.ConnectionState().PeerCertificates
	if len(peers) == 0 {
		d.pair(ctx, conn, hello)
		return
	}
	d.serveDevice(ctx, conn, bufferedConn{Conn: conn, reader: reader}, peers[0], hello)
}

func (d *deviceListener) pair(ctx context.Context, conn net.Conn, hello deviceHello) {
	code, err := devices.ParsePairingCode(hello.Code)
	if err != nil {
		writeDeviceReply(conn, deviceReply{Reason: refusalReason(err)})
		return
	}
	certificate, err := d.redeem(code, hello.CSR)
	if errors.Is(err, devices.ErrAwaitingApproval) {
		certificate, err = d.awaitCertificate(ctx, code, hello.CSR)
	}
	switch {
	case errors.Is(err, devices.ErrAwaitingApproval):
		writeDeviceReply(conn, deviceReply{Status: deviceStatusPending})
	case err != nil:
		writeDeviceReply(conn, deviceReply{Reason: refusalReason(err)})
	default:
		writeDeviceReply(conn, deviceReply{Status: deviceStatusIssued, Certificate: certificate, Authority: d.authority.AuthorityCertificate().Raw})
	}
}

func (d *deviceListener) redeem(code devices.PairingCode, csr []byte) ([]byte, error) {
	var certificate []byte
	err := d.store.UpdateDevices(func(registry *devices.Registry) error {
		issued, pairErr := registry.Pair(d.clock(), code, csr)
		certificate = issued
		return pairErr
	})
	return certificate, err
}

func (d *deviceListener) awaitCertificate(ctx context.Context, code devices.PairingCode, csr []byte) ([]byte, error) {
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
			certificate, err := d.redeem(code, csr)
			if !errors.Is(err, devices.ErrAwaitingApproval) {
				return certificate, err
			}
		}
	}
}

func (d *deviceListener) approved() bool {
	registry := d.store.DeviceRegistry()
	return registry.Pairing != nil && registry.Pairing.Issued != nil
}

func (d *deviceListener) serveDevice(ctx context.Context, conn *tls.Conn, stream net.Conn, cert *x509.Certificate, hello deviceHello) {
	now := d.clock()
	verified, err := d.authority.VerifyClient(cert, now)
	if err != nil {
		d.refuse(conn, err)
		return
	}
	registry := d.store.DeviceRegistry()
	principal, err := registry.Authenticate(verified, now)
	if err != nil {
		d.refuse(conn, err)
		return
	}
	deviceID, err := devices.ParseDeviceID(cert.Subject.CommonName)
	if err != nil {
		d.refuse(conn, err)
		return
	}
	if err := d.store.UpdateDevices(func(reg *devices.Registry) error { return reg.Seen(deviceID, now) }); err != nil {
		d.refuse(conn, err)
		return
	}
	watchCtx, stopWatch := context.WithCancel(ctx)
	watched := d.watchStatus(watchCtx, deviceID, stream)
	defer func() {
		stopWatch()
		<-watched
	}()
	switch hello.Channel {
	case DeviceChannelCommand:
		writeDeviceReply(conn, deviceReply{Status: deviceStatusOpen})
		handleCommandConn(watchCtx, stream, d.hub.deviceCommands(principal), defaultCommandReadTimeout)
	case DeviceChannelEvents:
		if !d.hub.mayWatchEvents(principal) {
			writeDeviceReply(conn, deviceReply{Reason: reasonForbidden})
			return
		}
		writeDeviceReply(conn, deviceReply{Status: deviceStatusOpen})
		d.hub.eventSocket.add(stream)
		<-watched
	default:
		writeDeviceReply(conn, deviceReply{Reason: reasonChannel})
	}
}

func (d *deviceListener) refuse(conn net.Conn, cause error) {
	reason := refusalReason(cause)
	slog.Info("device connection refused", "reason", reason)
	writeDeviceReply(conn, deviceReply{Reason: reason})
}

func (d *deviceListener) watchStatus(ctx context.Context, deviceID devices.DeviceID, conn net.Conn) <-chan struct{} {
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		ticker := time.NewTicker(deviceStatusInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !d.activeDevice(deviceID) {
					closeRead(conn)
					return
				}
			}
		}
	}()
	return finished
}

func (d *deviceListener) activeDevice(deviceID devices.DeviceID) bool {
	registry := d.store.DeviceRegistry()
	device, found := registry.Find(deviceID)
	return found && device.StatusAt(d.clock()) == devices.StatusActive
}
