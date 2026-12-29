package memorylink

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"log/slog"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	natsserver "github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/memory"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func TestResolverRemoteMemoryOverMTLS(t *testing.T) {
	dir := genTestCerts(t)
	setTLSEnv(t, dir)
	serverCreds, err := TLSFromEnv().ServerCredentials()
	if err != nil {
		t.Fatalf("server creds: %v", err)
	}
	natsURL, key := startRemoteMemory(t, recordingMem{}, grpc.Creds(serverCreds))

	r, err := NewResolver(Settings{Messages: clitext.NewMessages(), Log: slog.New(slog.DiscardHandler), Remote: true, Servers: natsURL, TLS: TLSFromEnv(), Announce: key})
	if err != nil {
		t.Fatalf("resolver over mTLS: %v", err)
	}
	r.settle = quickSettle
	mem, _, err := r.Memory(context.Background(), remotePlugin(), func(string) string { return "" })
	if err != nil {
		t.Fatalf("remote resolve over mTLS: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if recordErr := mem.Record(ctx, memory.Node{Key: "k"}); recordErr != nil {
		t.Fatalf("Record over mTLS: %v", recordErr)
	}

	plain := testResolver(t, true, natsURL)
	plain.announceKey = key
	plain.settle = quickSettle
	memPlain, _, err := plain.Memory(context.Background(), remotePlugin(), func(string) string { return "" })
	if err != nil {
		t.Fatalf("resolve (lazy dial) should not fail: %v", err)
	}
	rctx, rcancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer rcancel()
	if err := memPlain.Record(rctx, memory.Node{Key: "k"}); err == nil {
		t.Fatal("a plaintext client must be rejected by the mTLS server")
	}
}

func TestResolverRemoteMemoryRefusesX25519OnlyServer(t *testing.T) {
	dir := genTestCerts(t)
	setTLSEnv(t, dir)
	natsURL, key := startRemoteMemory(t, recordingMem{}, grpc.Creds(x25519OnlyServerCreds(t, dir)))

	r, err := NewResolver(Settings{Messages: clitext.NewMessages(), Log: slog.New(slog.DiscardHandler), Remote: true, Servers: natsURL, TLS: TLSFromEnv(), Announce: key})
	if err != nil {
		t.Fatalf("resolver over mTLS: %v", err)
	}
	r.settle = quickSettle
	mem, _, err := r.Memory(context.Background(), remotePlugin(), func(string) string { return "" })
	if err != nil {
		t.Fatalf("resolve (lazy dial) should not fail: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	recordErr := mem.Record(ctx, memory.Node{Key: "k"})
	st, _ := status.FromError(recordErr)
	if st.Code() != codes.Unavailable || !strings.Contains(st.Message(), "tls: handshake failure") {
		t.Fatalf("a server offering only X25519 must fail the TLS handshake, got %v", recordErr)
	}
}

func startRemoteMemory(t *testing.T, mem memory.Memory, opts ...grpc.ServerOption) (string, transport.AnnounceKey) {
	t.Helper()
	natsURL := startNATS(t)
	key := testAnnounceKey(t)
	t.Cleanup(announceMemory(t, natsURL, mem, opts...))
	return natsURL, key
}

func startNATS(t *testing.T) string {
	t.Helper()
	srv, err := natsserver.NewServer(&natsserver.Options{Host: "127.0.0.1", Port: -1})
	if err != nil {
		t.Fatalf("nats server: %v", err)
	}
	go srv.Start()
	if !srv.ReadyForConnections(2 * time.Second) {
		t.Fatal("nats not ready")
	}
	t.Cleanup(srv.Shutdown)
	return srv.ClientURL()
}

func announceMemory(t *testing.T, natsURL string, mem memory.Memory, opts ...grpc.ServerOption) func() {
	t.Helper()
	return announceMemoryAs(t, natsURL, "memory-0", mem, opts...)
}

func announceMemoryAs(t *testing.T, natsURL, instance string, mem memory.Memory, opts ...grpc.ServerOption) func() {
	t.Helper()
	lis, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	gs := grpc.NewServer(opts...)
	transport.RegisterMemorySkeleton(gs, mem)
	go func() { obs.LogCleanup(gs.Serve(lis)) }()

	nc, err := nats.Connect(natsURL)
	if err != nil {
		t.Fatalf("nats connect: %v", err)
	}
	key := testAnnounceKey(t)
	ann := transport.Announcement{
		Kind:       "sqlite",
		Category:   contracts.CategoryMemory,
		GrpcAddr:   lis.Addr().String(),
		InstanceID: instance,
		Memory:     transport.MemoryCapabilitiesOf(mem),
	}
	stopped := make(chan struct{})
	ended := make(chan struct{})
	tick := pollEvery(t, 100*time.Millisecond)
	go func() {
		defer close(ended)
		for {
			obs.LogCleanup(transport.Announce(nc, ann, key))
			select {
			case <-stopped:
				return
			case <-tick:
			}
		}
	}()
	return sync.OnceFunc(func() {
		close(stopped)
		<-ended
		nc.Close()
		gs.Stop()
	})
}

func setTLSEnv(t *testing.T, dir string) {
	t.Helper()
	t.Setenv(transport.EnvTLSCA, filepath.Join(dir, "ca.pem"))
	t.Setenv(transport.EnvTLSCert, filepath.Join(dir, "leaf.pem"))
	t.Setenv(transport.EnvTLSKey, filepath.Join(dir, "leaf-key.pem"))
}

func x25519OnlyServerCreds(t *testing.T, dir string) credentials.TransportCredentials {
	t.Helper()
	cert, err := tls.LoadX509KeyPair(filepath.Join(dir, "leaf.pem"), filepath.Join(dir, "leaf-key.pem"))
	if err != nil {
		t.Fatalf("load leaf: %v", err)
	}
	caPEM, err := os.ReadFile(filepath.Join(dir, "ca.pem"))
	if err != nil {
		t.Fatalf("read ca: %v", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		t.Fatal("ca pem holds no certificate")
	}
	return credentials.NewTLS(&tls.Config{
		Certificates:     []tls.Certificate{cert},
		ClientCAs:        pool,
		ClientAuth:       tls.RequireAndVerifyClientCert,
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{tls.X25519},
	})
}

func genTestCerts(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("ca key: %v", err)
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "herrscher-test-ca"},
		NotBefore:             time.Unix(0, 0),
		NotAfter:              time.Unix(1<<31, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("ca cert: %v", err)
	}
	writePEM(t, filepath.Join(dir, "ca.pem"), "CERTIFICATE", caDER)
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatalf("parse ca: %v", err)
	}

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("leaf key: %v", err)
	}
	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Unix(0, 0),
		NotAfter:     time.Unix(1<<31, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("leaf cert: %v", err)
	}
	writePEM(t, filepath.Join(dir, "leaf.pem"), "CERTIFICATE", leafDER)
	keyDER, err := x509.MarshalECPrivateKey(leafKey)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	writePEM(t, filepath.Join(dir, "leaf-key.pem"), "EC PRIVATE KEY", keyDER)
	return dir
}

func writePEM(t *testing.T, path, typ string, der []byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer obs.CloseRead(f)
	if err := pem.Encode(f, &pem.Block{Type: typ, Bytes: der}); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
}
