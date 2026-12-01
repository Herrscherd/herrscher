package discovery

import (
	"context"
	"crypto/tls"
	"crypto/x509"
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
			peers[index].DaemonChain = true
		})
	}
	probes.Wait()
}

func probeTailnetPeer(ctx context.Context, address string, port int) (Fingerprint, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	var fingerprint Fingerprint
	dialer := tls.Dialer{Config: probeTLSConfig(&fingerprint)}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(address, strconv.Itoa(port)))
	if err != nil {
		return Fingerprint{}, err
	}
	if err := conn.Close(); err != nil {
		return Fingerprint{}, err
	}
	return fingerprint, nil
}

func daemonFingerprint(chain []*x509.Certificate) (Fingerprint, error) {
	authority, err := devices.DaemonAuthority(chain)
	if err != nil {
		return Fingerprint{}, err
	}
	return ParseFingerprint(devices.KeyFingerprint(authority.RawSubjectPublicKeyInfo)[:fingerprintLength])
}
