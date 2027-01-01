// Package tailscale reads the local API of tailscaled, the daemon that joins this machine to its tailnet.
package tailscale

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// The constants name the local API of tailscaled on Linux and bound the size of its answers.
const (
	DefaultSocket = "/var/run/tailscale/tailscaled.sock"
	StatusPath    = "/localapi/v0/status"
	SelfQuery     = "peers=false"
	whoisPath     = "/localapi/v0/whois"
	apiOrigin     = "http://local-tailscaled.sock"
	MaxBody       = 4 << 20
)

// The errors name the ways a read of tailscaled can fail, each wrapped so that callers match it with errors.Is.
var (
	ErrStatus      = errors.New("tailscale refused its request")
	ErrTooLarge    = errors.New("tailscale answer is too large to read")
	ErrUnavailable = localized.NewSentinel(clitext.DeviceFaultTailscaleUnavailable, "tailscaled does not answer on its socket")
	ErrTimeout     = errors.New("tailscaled did not answer in time")
	ErrNoAddress   = localized.NewSentinel(clitext.DeviceFaultTailnetAddress, "this node has no address on the tailnet")
	ErrUnknownPeer = errors.New("tailscale does not know the peer")
)

// TimeoutError is a read of tailscaled cut by a deadline of After; it matches ErrTimeout through Err.
type TimeoutError struct {
	After time.Duration
	Err   error
}

func (e *TimeoutError) Error() string { return e.Err.Error() }

func (e *TimeoutError) Unwrap() error { return e.Err }

// Phrase writes the deadline in lang, and keeps the words that Err adds to ErrTimeout.
func (e *TimeoutError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	phrase := messages.For(lang).Text(clitext.DeviceFaultTailscaleTimeout, clitext.Params{clitext.ParamDuration: clitext.FormatDuration(lang, e.After)})
	return strings.Replace(e.Error(), ErrTimeout.Error(), phrase, 1)
}

// Client talks to the local API of tailscaled over its unix socket.
type Client struct {
	Socket string
}

// Node is the part of a tailscale node that herrscher reads.
type Node struct {
	StableID     string   `json:"StableID"`
	HostName     string   `json:"HostName"`
	DNSName      string   `json:"DNSName"`
	TailscaleIPs []string `json:"TailscaleIPs"`
	Online       bool     `json:"Online"`
}

// Status is the answer of the status endpoint: the local node and its peers.
type Status struct {
	Self Node            `json:"Self"`
	Peer map[string]Node `json:"Peer"`
}

// Identity is the node and the user login that tailscaled attributes to a peer address.
type Identity struct {
	StableID string
	Login    string
}

type whoisReply struct {
	Node        Node `json:"Node"`
	UserProfile struct {
		LoginName string `json:"LoginName"`
	} `json:"UserProfile"`
}

// Get reads the answer of path, bounded by MaxBody, and returns its body with the HTTP status code.
func (c Client) Get(ctx context.Context, path string) ([]byte, int, error) {
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var dialer net.Dialer
		return dialer.DialContext(ctx, "unix", c.Socket)
	}}
	client := &http.Client{Transport: transport}
	defer client.CloseIdleConnections()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, apiOrigin+path, http.NoBody)
	if err != nil {
		return nil, 0, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, 0, err
	}
	if response.StatusCode != http.StatusOK {
		return nil, response.StatusCode, errors.Join(fmt.Errorf("%w: %s", ErrStatus, response.Status), response.Body.Close())
	}
	body, readErr := io.ReadAll(io.LimitReader(response.Body, MaxBody+1))
	if err := errors.Join(readErr, response.Body.Close()); err != nil {
		return nil, response.StatusCode, err
	}
	if len(body) > MaxBody {
		return nil, response.StatusCode, ErrTooLarge
	}
	return body, response.StatusCode, nil
}

// Self reads the local node of tailscaled alone, without asking for its peers. A daemon that is absent or stopped
// is ErrUnavailable, one that does not answer before the deadline of ctx is ErrTimeout, and a cancelled ctx stays context.Canceled.
func (c Client) Self(ctx context.Context) (Node, error) {
	status, err := c.readStatus(ctx, StatusPath+"?"+SelfQuery)
	return status.Self, err
}

func (c Client) readStatus(ctx context.Context, path string) (Status, error) {
	body, _, err := c.Get(ctx, path)
	switch {
	case err == nil:
	case errors.Is(err, ErrStatus), errors.Is(err, ErrTooLarge):
		return Status{}, err
	case errors.Is(err, context.Canceled):
		return Status{}, err
	case errors.Is(err, context.DeadlineExceeded):
		return Status{}, fmt.Errorf("%w: %w", ErrTimeout, err)
	default:
		return Status{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	var status Status
	if err := json.Unmarshal(body, &status); err != nil {
		return Status{}, err
	}
	return status, nil
}

// WhoIs asks tailscaled which node and user own the peer address remote. An address tailscaled does not know is ErrUnknownPeer.
func (c Client) WhoIs(ctx context.Context, remote netip.AddrPort) (Identity, error) {
	query := url.Values{"addr": {remote.String()}}
	body, status, err := c.Get(ctx, whoisPath+"?"+query.Encode())
	if status == http.StatusNotFound {
		return Identity{}, fmt.Errorf("%w: %w", ErrUnknownPeer, err)
	}
	if err != nil {
		return Identity{}, err
	}
	var reply whoisReply
	if err := json.Unmarshal(body, &reply); err != nil {
		return Identity{}, err
	}
	if reply.Node.StableID == "" {
		return Identity{}, ErrUnknownPeer
	}
	return Identity{StableID: reply.Node.StableID, Login: reply.UserProfile.LoginName}, nil
}

// Addresses returns the tailnet addresses of the node, and refuses a node that has none.
func (n Node) Addresses() ([]netip.Addr, error) {
	addresses := make([]netip.Addr, 0, len(n.TailscaleIPs))
	for _, text := range n.TailscaleIPs {
		address, err := netip.ParseAddr(text)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrNoAddress, err)
		}
		addresses = append(addresses, address)
	}
	if len(addresses) == 0 {
		return nil, ErrNoAddress
	}
	return addresses, nil
}

// MagicDNSName is the name of the node without the trailing dot that DNS answers carry.
func (n Node) MagicDNSName() string {
	return strings.TrimSuffix(n.DNSName, ".")
}
