package discovery

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devices"
)

const (
	probeConcurrency = 8
	probeTimeout     = time.Second
)

var errNotTLS = errors.New("the probe connection is not TLS")

func verifyTailnetPeers(ctx context.Context, peers []Candidate, port int) {
	slots := make(chan struct{}, probeConcurrency)
	var probes sync.WaitGroup
	for index := range peers {
		probes.Go(func() {
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-slots }()
			fingerprint, err := probeTailnetPeer(ctx, peers[index].Address, port)
			if err != nil {
				slog.Debug("tailnet peer not verified", "peer", peers[index].Name, "err", err)
				return
			}
			peers[index].Fingerprint = fingerprint
			peers[index].Verified = true
		})
	}
	probes.Wait()
}

func probeTailnetPeer(ctx context.Context, address string, port int) (fingerprint Fingerprint, err error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	dialer := tls.Dialer{Config: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS13}}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(address, strconv.Itoa(port)))
	if err != nil {
		return Fingerprint{}, err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	tlsConn, ok := conn.(*tls.Conn)
	if !ok {
		return Fingerprint{}, errNotTLS
	}
	return daemonFingerprint(tlsConn.ConnectionState().PeerCertificates)
}

func daemonFingerprint(chain []*x509.Certificate) (Fingerprint, error) {
	authority, err := devices.DaemonAuthority(chain)
	if err != nil {
		return Fingerprint{}, err
	}
	return ParseFingerprint(devices.KeyFingerprint(authority.RawSubjectPublicKeyInfo)[:fingerprintLength])
}
