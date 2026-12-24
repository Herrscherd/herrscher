// Package tailscaletest gives the tests of the code that asks tailscaled a daemon of their own to answer it.
package tailscaletest

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
)

const (
	// DNSName is the name the daemon gives its own node.
	DNSName = "herrscher.tailnet.test"
	// PeerID is the stable identifier of the peer until SetStableID changes it.
	PeerID = "nNodeA"
	// PeerLogin is the login the daemon gives every peer.
	PeerLogin = "shan@example.test"

	whoisPath = "/localapi/v0/whois"
)

// WhoisAnswer is how the daemon answers when it is asked who a peer is.
type WhoisAnswer int

const (
	// WhoisKnown names the peer.
	WhoisKnown WhoisAnswer = iota
	// WhoisUnknown says that no peer has the address.
	WhoisUnknown
	// WhoisBroken fails.
	WhoisBroken
	// WhoisSilent never answers.
	WhoisSilent
)

// Daemon is a tailscaled whose answers the test decides.
type Daemon struct {
	mu          sync.Mutex
	status      string
	stableID    string
	whois       WhoisAnswer
	whoisCalls  int
	lastAddress string
	statusQuery string
}

// NewDaemon returns a daemon on the loopback address that knows every peer as PeerID.
func NewDaemon() *Daemon {
	return &Daemon{
		status:   fmt.Sprintf(`{"Self":{"StableID":"nSelf","DNSName":"%s.","TailscaleIPs":["127.0.0.1"],"Online":true}}`, DNSName),
		stableID: PeerID,
	}
}

// SetStableID changes the node the peers are known as.
func (d *Daemon) SetStableID(stableID string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stableID = stableID
}

// AnswerWhois changes how the daemon answers about its peers.
func (d *Daemon) AnswerWhois(answer WhoisAnswer) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.whois = answer
}

// SetStatus changes the body of the status answer.
func (d *Daemon) SetStatus(body string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.status = body
}

// WhoisCalls returns how many times the daemon was asked about a peer.
func (d *Daemon) WhoisCalls() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.whoisCalls
}

// AskedAddress returns the last address the daemon was asked about.
func (d *Daemon) AskedAddress() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.lastAddress
}

// AskedStatusQuery returns the query of the last status request.
func (d *Daemon) AskedStatusQuery() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.statusQuery
}

// ServeHTTP answers the status and whois requests of the local API.
func (d *Daemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case tailscale.StatusPath:
		obs.LogWriteFailure(io.WriteString(w, d.takeStatus(r.URL.RawQuery)))
	case whoisPath:
		d.serveWhois(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (d *Daemon) takeStatus(query string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.statusQuery = query
	return d.status
}

func (d *Daemon) takeWhois(address string) (WhoisAnswer, string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.whoisCalls++
	d.lastAddress = address
	return d.whois, d.stableID
}

func (d *Daemon) serveWhois(w http.ResponseWriter, r *http.Request) {
	answer, stableID := d.takeWhois(r.URL.Query().Get("addr"))
	switch answer {
	case WhoisSilent:
		<-r.Context().Done()
	case WhoisUnknown:
		http.Error(w, "peer not found", http.StatusNotFound)
	case WhoisBroken:
		http.Error(w, "boom", http.StatusInternalServerError)
	case WhoisKnown:
		obs.LogWriteFailure(fmt.Fprintf(w, `{"Node":{"StableID":%q},"UserProfile":{"LoginName":%q}}`, stableID, PeerLogin))
	}
}

// Client starts the daemon on a socket of its own until the test ends and returns a client of it.
func (d *Daemon) Client(tb testing.TB) tailscale.Client {
	tb.Helper()
	socket := SocketPath(tb)
	listener, err := (&net.ListenConfig{}).Listen(tb.Context(), "unix", socket)
	if err != nil {
		tb.Fatal(err)
	}
	server := &http.Server{Handler: d, ReadHeaderTimeout: time.Second}
	go func() { obs.LogCleanup(server.Serve(listener)) }()
	tb.Cleanup(func() { obs.LogCleanup(server.Close()) })
	return tailscale.Client{Socket: socket}
}

// SocketPath returns a path short enough for a unix socket, removed when the test ends.
func SocketPath(tb testing.TB) string {
	tb.Helper()
	dir, err := os.MkdirTemp("", "ts-")
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		if removeErr := os.RemoveAll(dir); removeErr != nil {
			tb.Error(removeErr)
		}
	})
	return filepath.Join(dir, "ts.sock")
}
