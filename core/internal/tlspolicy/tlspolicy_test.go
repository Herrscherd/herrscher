package tlspolicy

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

type handshakeOutcome struct {
	state     tls.ConnectionState
	clientErr error
	serverErr error
}

func TestHerrscherLinkNegotiatesTheHybridCurve(t *testing.T) {
	outcome := handshake(t, Herrscher(), Herrscher())
	if outcome.clientErr != nil {
		t.Fatal(outcome.clientErr)
	}
	if outcome.state.CurveID != tls.X25519MLKEM768 {
		t.Fatalf("negotiated curve %v, want X25519MLKEM768", outcome.state.CurveID)
	}
}

func TestHerrscherListenerRefusesAClientThatOffersOnlyX25519(t *testing.T) {
	outcome := handshake(t, Herrscher(), x25519OnlyClient())
	if outcome.clientErr == nil {
		t.Fatal("a client that offers only X25519 must be refused by a herrscher listener")
	}
	if outcome.serverErr == nil {
		t.Fatal("the herrscher listener must end the handshake it refuses")
	}
}

func TestThirdPartyClientKeepsTheX25519Fallback(t *testing.T) {
	outcome := handshake(t, x25519OnlyServer(), ThirdParty())
	if outcome.clientErr != nil {
		t.Fatal(outcome.clientErr)
	}
	if outcome.state.CurveID != tls.X25519 {
		t.Fatalf("negotiated curve %v, want the X25519 fallback", outcome.state.CurveID)
	}
}

func TestLegacyClientIsRefusedWithProtocolVersionAlert(t *testing.T) {
	outcome := handshake(t, Herrscher(), legacyClient())
	if outcome.clientErr == nil {
		t.Fatal("a TLS 1.2 client must be refused")
	}
	if !strings.Contains(outcome.clientErr.Error(), "protocol version not supported") {
		t.Fatalf("client error %q, want the protocol version alert", outcome.clientErr)
	}
}

func TestServerRejectsLegacyClientHello(t *testing.T) {
	outcome := handshake(t, Herrscher(), legacyClient())
	if outcome.serverErr == nil {
		t.Fatal("the server must reject a TLS 1.2 only ClientHello")
	}
	if !strings.Contains(outcome.serverErr.Error(), "unsupported versions") {
		t.Fatalf("server error %q, want an unsupported versions rejection", outcome.serverErr)
	}
}

func x25519OnlyClient() *tls.Config {
	return &tls.Config{
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{tls.X25519},
	}
}

func x25519OnlyServer() *tls.Config {
	return &tls.Config{
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{tls.X25519},
	}
}

func legacyClient() *tls.Config {
	return &tls.Config{
		MinVersion:         tls.VersionTLS10,
		MaxVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true,
	}
}

func handshake(t *testing.T, server, client *tls.Config) handshakeOutcome {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	server.Certificates = []tls.Certificate{selfSigned(t)}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := listener.Close(); closeErr != nil {
			t.Errorf("close listener: %v", closeErr)
		}
	})
	served := make(chan error, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			served <- acceptErr
			return
		}
		tlsConn := tls.Server(conn, server)
		handshakeErr := tlsConn.HandshakeContext(ctx)
		served <- errors.Join(handshakeErr, conn.Close())
	}()
	client.InsecureSkipVerify = true
	dialer := tls.Dialer{NetDialer: &net.Dialer{}, Config: client}
	conn, clientErr := dialer.DialContext(ctx, "tcp", listener.Addr().String())
	outcome := handshakeOutcome{serverErr: <-served, clientErr: clientErr}
	if conn != nil {
		t.Cleanup(func() {
			if closeErr := conn.Close(); closeErr != nil {
				t.Errorf("close client: %v", closeErr)
			}
		})
		if tlsConn, ok := conn.(*tls.Conn); ok {
			outcome.state = tlsConn.ConnectionState()
		}
	}
	return outcome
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
