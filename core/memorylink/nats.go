package memorylink

import (
	"net"
	"net/url"
	"strings"

	"github.com/nats-io/nats.go"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/tlspolicy"
	"github.com/Herrscherd/herrscher/core/localized"
)

const reconnectForever = -1

// ErrNATSNeedsTLSURL reports a plaintext NATS URL that points off this machine.
var ErrNATSNeedsTLSURL = localized.NewSentinel(clitext.HostFaultNatsNeedsTLSURL, "a NATS server off this machine needs a tls:// or wss:// URL: nats:// and ws:// are accepted only for localhost or a loopback address")

// ErrNATSURLNamesNoServer reports a NATS URL list with an empty or unreadable entry.
var ErrNATSURLNamesNoServer = localized.NewSentinel(clitext.HostFaultNatsURLNamesNoServer, "a NATS URL names no server or cannot be read: give each server, separated by commas, as host:port or as a URL")

// ConnectNATS dials the NATS servers listed in urls. A tls:// or wss:// server is reached under the third-party TLS
// policy, a plaintext URL is refused unless it points at this machine, and servers announced by the cluster are ignored.
// A connection that drops is opened again for as long as nobody closes it.
func ConnectNATS(urls string) (*nats.Conn, error) {
	asksForTLS, err := natsURLsAsksForTLS(urls)
	if err != nil {
		return nil, err
	}
	return nats.Connect(urls, natsOptions(asksForTLS)...)
}

func natsOptions(asksForTLS bool) []nats.Option {
	options := []nats.Option{nats.IgnoreDiscoveredServers(), nats.MaxReconnects(reconnectForever)}
	if !asksForTLS {
		return options
	}
	return append(options, func(options *nats.Options) error {
		options.TLSConfig = tlspolicy.EnforceThirdParty(options.TLSConfig)
		return nil
	})
}

func natsURLsAsksForTLS(urls string) (bool, error) {
	asksForTLS := false
	for server := range strings.SplitSeq(urls, ",") {
		secure, err := natsURLIsSecure(strings.TrimSpace(server))
		if err != nil {
			return false, err
		}
		asksForTLS = asksForTLS || secure
	}
	return asksForTLS, nil
}

func natsURLIsSecure(server string) (bool, error) {
	if !strings.Contains(server, "://") {
		server = "nats://" + server
	}
	parsed, err := url.Parse(server)
	if err != nil || parsed.Hostname() == "" {
		return false, ErrNATSURLNamesNoServer
	}
	switch strings.ToLower(parsed.Scheme) {
	case "tls", "wss":
		return true, nil
	}
	if !natsHostIsThisMachine(parsed.Hostname()) {
		return false, ErrNATSNeedsTLSURL
	}
	return false, nil
}

func natsHostIsThisMachine(host string) bool {
	if strings.EqualFold(strings.TrimSuffix(host, "."), "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
