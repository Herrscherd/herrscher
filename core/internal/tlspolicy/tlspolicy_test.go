package tlspolicy

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"testing"
	"time"
)

func TestHandshakeNegotiatesTheHybridCurve(t *testing.T) {
	state := handshake(t, tls.VersionTLS13)
	if state.CurveID != tls.X25519MLKEM768 {
		t.Fatalf("negotiated curve %v, want X25519MLKEM768", state.CurveID)
	}
}

func TestClientBelowTLS13IsRefused(t *testing.T) {
	if _, err := tryHandshake(t, tls.VersionTLS12); err == nil {
		t.Fatal("a TLS 1.2 client must be refused")
	}
}

func handshake(t *testing.T, clientMax uint16) tls.ConnectionState {
	t.Helper()
	state, err := tryHandshake(t, clientMax)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func tryHandshake(t *testing.T, clientMax uint16) (tls.ConnectionState, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	server := Base()
	server.Certificates = []tls.Certificate{selfSigned(t)}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	served := make(chan error, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			served <- acceptErr
			return
		}
		defer conn.Close()
		tlsConn := tls.Server(conn, server)
		served <- tlsConn.HandshakeContext(ctx)
	}()
	client := Base()
	client.InsecureSkipVerify = true
	client.MaxVersion = clientMax
	dialer := tls.Dialer{NetDialer: &net.Dialer{}, Config: client}
	conn, err := dialer.DialContext(ctx, "tcp", listener.Addr().String())
	if err != nil {
		return tls.ConnectionState{}, err
	}
	defer conn.Close()
	state := conn.(*tls.Conn).ConnectionState()
	<-served
	return state, nil
}

func selfSigned(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}
