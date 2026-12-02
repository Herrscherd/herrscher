package tailscale

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"testing"
)

const peerAddressText = "100.64.0.7:41641"

func peerAddress() netip.AddrPort {
	return netip.MustParseAddrPort(peerAddressText)
}

func serveWhoIs(t *testing.T, status int, body string) Client {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "tailscaled.sock")
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != whoisPath || r.URL.Query().Get("addr") != peerAddressText {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		if _, writeErr := w.Write([]byte(body)); writeErr != nil {
			t.Error(writeErr)
		}
	})}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	t.Cleanup(func() {
		if closeErr := server.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		if serveErr := <-served; !errors.Is(serveErr, http.ErrServerClosed) {
			t.Error(serveErr)
		}
	})
	return Client{Socket: socket}
}

func TestWhoIsReturnsTheNodeAndTheLoginOfThePeer(t *testing.T) {
	client := serveWhoIs(t, http.StatusOK, `{"Node":{"StableID":"nPeer"},"UserProfile":{"LoginName":"ops@example.com"}}`)
	identity, err := client.WhoIs(context.Background(), peerAddress())
	if err != nil {
		t.Fatal(err)
	}
	want := Identity{StableID: "nPeer", Login: "ops@example.com"}
	if identity != want {
		t.Fatalf("got %+v, want %+v", identity, want)
	}
}

func TestWhoIsRefusesAPeerWhoseNodeHasNoStableID(t *testing.T) {
	client := serveWhoIs(t, http.StatusOK, `{"Node":{},"UserProfile":{"LoginName":"ops@example.com"}}`)
	if _, err := client.WhoIs(context.Background(), peerAddress()); !errors.Is(err, ErrUnknownPeer) {
		t.Fatalf("got %v, want ErrUnknownPeer", err)
	}
}

func TestWhoIsTreatsANotFoundAnswerAsAnUnknownPeer(t *testing.T) {
	client := serveWhoIs(t, http.StatusNotFound, "no match for IP:port")
	if _, err := client.WhoIs(context.Background(), peerAddress()); !errors.Is(err, ErrUnknownPeer) {
		t.Fatalf("got %v, want ErrUnknownPeer", err)
	}
}

func TestWhoIsKeepsAnotherRefusalTyped(t *testing.T) {
	client := serveWhoIs(t, http.StatusForbidden, "denied")
	_, err := client.WhoIs(context.Background(), peerAddress())
	if !errors.Is(err, ErrStatus) || errors.Is(err, ErrUnknownPeer) {
		t.Fatalf("got %v, want ErrStatus and not ErrUnknownPeer", err)
	}
}

func TestSelfKeepsACancelledContextApartFromAnAbsentDaemon(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "tailscaled.sock")
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr == nil {
			accepted <- conn
		}
	}()
	t.Cleanup(func() {
		if closeErr := listener.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	held := make(chan net.Conn, 1)
	go func() {
		conn := <-accepted
		cancel()
		held <- conn
	}()
	_, err = Client{Socket: socket}.Self(ctx)
	if closeErr := (<-held).Close(); closeErr != nil {
		t.Error(closeErr)
	}
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrUnavailable) || errors.Is(err, ErrTimeout) {
		t.Fatalf("Self with a cancelled context = %v, want context.Canceled and neither ErrUnavailable nor ErrTimeout", err)
	}
}
