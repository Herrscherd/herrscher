package discovery

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devices"
)

func newDaemonCertificate(t *testing.T) (*devices.Authority, tls.Certificate) {
	t.Helper()
	authority, certificate, err := (&devices.AuthorityGate{}).LoadListener(context.Background(), t.TempDir(), time.Now(), rand.Reader, false, []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	return authority, certificate
}

func daemonTLSConfig(authority *devices.Authority, certificate tls.Certificate) *tls.Config {
	return &tls.Config{
		Certificates: []tls.Certificate{certificate},
		ClientAuth:   tls.RequestClientCert,
		ClientCAs:    authority.ClientPool(),
		MinVersion:   tls.VersionTLS13,
	}
}

func selfSignedCertificate(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "somebody else"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func listenLoopback(t *testing.T) net.Listener {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := listener.Close(); err != nil {
			t.Errorf("closing the test listener: %v", err)
		}
	})
	return listener
}

func portOf(t *testing.T, listener net.Listener) int {
	t.Helper()
	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("listener address %v is not TCP", listener.Addr())
	}
	return address.Port
}

func serveDaemon(t *testing.T, config *tls.Config) (int, <-chan int64) {
	t.Helper()
	listener := listenLoopback(t)
	served := make(chan int64, 16)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				served <- serveOneDaemonConnection(conn, config)
			}()
		}
	}()
	return portOf(t, listener), served
}

func serveOneDaemonConnection(conn net.Conn, config *tls.Config) int64 {
	tlsConn := tls.Server(conn, config)
	defer closeTestConnection(tlsConn)
	ctx, cancel := context.WithTimeout(context.Background(), SourceDeadline)
	defer cancel()
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		return -1
	}
	received, err := io.Copy(io.Discard, tlsConn)
	if err != nil {
		slog.Debug("the test daemon stopped reading", "err", err)
	}
	return received
}

func closeTestConnection(conn net.Conn) {
	if err := conn.Close(); err != nil {
		slog.Debug("closing a test connection", "err", err)
	}
}

func serveHolding(t *testing.T) (int, *atomic.Int64) {
	t.Helper()
	listener := listenLoopback(t)
	var accepted atomic.Int64
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			accepted.Add(1)
			go func() {
				defer closeTestConnection(conn)
				if _, err := io.Copy(io.Discard, conn); err != nil {
					slog.Debug("draining a held connection", "err", err)
				}
			}()
		}
	}()
	return portOf(t, listener), &accepted
}

func TestAHerrscherDaemonIsVerifiedWithItsAuthorityFingerprint(t *testing.T) {
	authority, certificate := newDaemonCertificate(t)
	port, _ := serveDaemon(t, daemonTLSConfig(authority, certificate))
	peers := []Candidate{{Name: "build1", Address: "127.0.0.1", Route: RouteTailnet}}

	verifyTailnetPeers(context.Background(), peers, port)

	want := devices.KeyFingerprint(authority.AuthorityCertificate().RawSubjectPublicKeyInfo)[:fingerprintLength]
	if !peers[0].DaemonChain {
		t.Fatalf("a peer serving a herrscher daemon certificate is not verified: %+v", peers[0])
	}
	if peers[0].Fingerprint.String() != want {
		t.Fatalf("fingerprint %q, want the authority fingerprint %q", peers[0].Fingerprint.String(), want)
	}
}

func TestTheFingerprintOfAnotherAuthorityIsNotTheSame(t *testing.T) {
	authority, certificate := newDaemonCertificate(t)
	port, _ := serveDaemon(t, daemonTLSConfig(authority, certificate))
	other, _ := newDaemonCertificate(t)
	peers := []Candidate{{Name: "build1", Address: "127.0.0.1", Route: RouteTailnet}}

	verifyTailnetPeers(context.Background(), peers, port)

	otherFingerprint := devices.KeyFingerprint(other.AuthorityCertificate().RawSubjectPublicKeyInfo)[:fingerprintLength]
	if peers[0].Fingerprint.String() == otherFingerprint {
		t.Fatal("a peer was given the fingerprint of an authority that did not sign its certificate")
	}
}

func TestAPeerPresentingAnotherCertificateStaysUnverified(t *testing.T) {
	port, _ := serveDaemon(t, &tls.Config{Certificates: []tls.Certificate{selfSignedCertificate(t)}, MinVersion: tls.VersionTLS13})
	peers := []Candidate{{Name: "phone", Address: "127.0.0.1", Route: RouteTailnet}}

	verifyTailnetPeers(context.Background(), peers, port)

	if peers[0].DaemonChain || !peers[0].Fingerprint.IsZero() {
		t.Fatalf("a foreign certificate was verified: %+v", peers[0])
	}
}

func TestASilentPeerStaysUnverifiedWithinTheDeadline(t *testing.T) {
	port, _ := serveHolding(t)
	peers := []Candidate{{Name: "silent", Address: "127.0.0.1", Route: RouteTailnet}}
	ctx, cancel := context.WithTimeout(context.Background(), SourceDeadline)
	defer cancel()

	started := time.Now()
	verifyTailnetPeers(ctx, peers, port)
	elapsed := time.Since(started)

	if peers[0].DaemonChain {
		t.Fatal("a peer that never answers the handshake was verified")
	}
	if elapsed > SourceDeadline {
		t.Fatalf("a silent peer held the probe for %v, past the source deadline %v", elapsed, SourceDeadline)
	}
}

func TestTheProbeSendsNothingAfterTheHandshake(t *testing.T) {
	authority, certificate := newDaemonCertificate(t)
	port, served := serveDaemon(t, daemonTLSConfig(authority, certificate))
	peers := []Candidate{{Name: "build1", Address: "127.0.0.1", Route: RouteTailnet}}

	verifyTailnetPeers(context.Background(), peers, port)

	select {
	case received := <-served:
		if received != 0 {
			t.Fatalf("the probe wrote %d bytes after the handshake", received)
		}
	case <-time.After(SourceDeadline):
		t.Fatal("the daemon never saw the probe close")
	}
}

func TestTheProbesAreCappedInConcurrency(t *testing.T) {
	port, _ := serveHolding(t)
	peers := make([]Candidate, 16)
	for index := range peers {
		peers[index] = Candidate{Name: "peer", Address: "127.0.0.1", Route: RouteTailnet}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	started := time.Now()
	verifyTailnetPeers(ctx, peers, port)
	elapsed := time.Since(started)

	if elapsed < 2*probeTimeout {
		t.Fatalf("%d silent peers were all probed at once in %v, want two waves of %v at most %d per wave", len(peers), elapsed, probeTimeout, probeConcurrency)
	}
}

func TestTheTailscaleSourceVerifiesTheHerrscherPeersOnThePort(t *testing.T) {
	authority, certificate := newDaemonCertificate(t)
	port, _ := serveDaemon(t, daemonTLSConfig(authority, certificate))
	status := `{"Peer":{"a":{"HostName":"build1","TailscaleIPs":["127.0.0.1"],"Online":true}}}`
	socket := serveUnix(t, func(w http.ResponseWriter, _ *http.Request) error {
		_, writeErr := w.Write([]byte(status))
		return writeErr
	})

	found, err := Tailscale{Socket: socket, ProbePort: port}.Find(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || !found[0].DaemonChain {
		t.Fatalf("got %+v, want one verified peer", found)
	}
}

func TestWithoutAProbePortNoPeerIsDialed(t *testing.T) {
	port, accepted := serveHolding(t)
	status := `{"Peer":{"a":{"HostName":"build1","TailscaleIPs":["127.0.0.1"],"Online":true}}}`
	socket := serveUnix(t, func(w http.ResponseWriter, _ *http.Request) error {
		_, writeErr := w.Write([]byte(status))
		return writeErr
	})

	found, err := Tailscale{Socket: socket}.Find(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].DaemonChain {
		t.Fatalf("got %+v, want one unverified peer", found)
	}
	if accepted.Load() != 0 {
		t.Fatalf("a source without a probe port dialed %d peers on %s", accepted.Load(), strconv.Itoa(port))
	}
}

func TestTheJSONMarksADaemonChainWithoutClaimingIdentity(t *testing.T) {
	body, err := json.Marshal(Candidate{Name: "build1", Route: RouteTailnet, DaemonChain: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"daemon_chain":true`) || strings.Contains(string(body), "verified") {
		t.Fatalf("the JSON of a recognised chain is %s, want daemon_chain and no verified key", body)
	}
}
