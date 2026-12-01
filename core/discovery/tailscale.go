package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"

	"github.com/Herrscherd/herrscher/core/internal/tailscale"
)

const (
	tailscaleSocketPath = tailscale.DefaultSocket
	tailscaleMaxBody    = tailscale.MaxBody
)

// ErrTailscaleStatus reports a status request that tailscaled answered with a
// status other than 200 OK.
var ErrTailscaleStatus = tailscale.ErrStatus

// ErrTailscaleTooLarge reports a tailscale status larger than the source reads.
var ErrTailscaleTooLarge = tailscale.ErrTooLarge

// Tailscale lists the online peers of the tailnet through the local API of
// tailscaled. Without Tailscale on the machine, the socket is missing and the
// source is empty, not failed. A socket that refuses connections, left behind by a
// tailscaled that stopped, makes the source unavailable. The socket path is the
// Linux one: DefaultSources adds this source on Linux only, since the other
// systems keep their socket elsewhere and are not read yet.
type Tailscale struct {
	Socket    string
	ProbePort int
}

// NewTailscale returns the source that reads the default Linux socket of tailscaled, and that probes the peers on
// probePort when it is not zero.
func NewTailscale(probePort int) Tailscale {
	return Tailscale{Socket: tailscaleSocketPath, ProbePort: probePort}
}

// Name returns the label of the tailnet source.
func (Tailscale) Name() string {
	return "tailscale"
}

// Find returns one candidate per online peer of the tailnet. Peers are proposed
// as reachable machines; when ProbePort is set, a peer that presents the
// certificate chain of a herrscher daemon on that port is marked verified, and
// the others stay unverified without failing the source.
func (source Tailscale) Find(ctx context.Context) ([]Candidate, error) {
	ctx, cancel := context.WithTimeout(ctx, SourceDeadline)
	defer cancel()

	body, err := source.status(ctx)
	if err != nil {
		return nil, err
	}
	if body == nil {
		return nil, nil
	}
	found, err := candidatesFromTailscaleStatus(body)
	if err != nil {
		return nil, err
	}
	if source.ProbePort > 0 {
		verifyTailnetPeers(ctx, found, source.ProbePort)
	}
	return found, nil
}

func (source Tailscale) status(ctx context.Context) ([]byte, error) {
	body, _, err := tailscale.Client{Socket: source.Socket}.Get(ctx, tailscale.StatusPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return body, err
}

func candidatesFromTailscaleStatus(body []byte) ([]Candidate, error) {
	var status tailscale.Status
	if err := json.Unmarshal(body, &status); err != nil {
		return nil, err
	}
	var found []Candidate
	for _, peer := range status.Peer {
		if !peer.Online {
			continue
		}
		address := tailscaleAddress(peer)
		if address == "" {
			continue
		}
		found = append(found, Candidate{
			Name:    plainText(peer.HostName),
			Address: plainText(address),
			Route:   RouteTailnet,
		})
	}
	return found, nil
}

func tailscaleAddress(peer tailscale.Node) string {
	if name := peer.MagicDNSName(); name != "" {
		return name
	}
	if len(peer.TailscaleIPs) > 0 {
		return peer.TailscaleIPs[0]
	}
	return ""
}
