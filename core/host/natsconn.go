package host

import (
	"errors"
	"strings"

	"github.com/nats-io/nats.go"

	"github.com/Herrscherd/herrscher/core/internal/tlspolicy"
)

// ErrNATSNeedsTLSURL reports a NATS server that requires TLS reached through a URL that does not ask for it.
var ErrNATSNeedsTLSURL = errors.New("the NATS server requires TLS: write its URL with tls://")

// ConnectNATS dials the NATS server at url. A tls:// or wss:// server is reached under the third-party TLS policy, and
// a server that requires TLS behind a plaintext URL is refused instead of being upgraded with weaker settings.
func ConnectNATS(url string) (*nats.Conn, error) {
	asksForTLS := natsURLAsksForTLS(url)
	conn, err := nats.Connect(url, natsTLSOptions(asksForTLS)...)
	if err != nil {
		return nil, err
	}
	if err := refuseUnaskedTLS(asksForTLS, conn.TLSRequired()); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func refuseUnaskedTLS(asksForTLS, serverRequiresTLS bool) error {
	if serverRequiresTLS && !asksForTLS {
		return ErrNATSNeedsTLSURL
	}
	return nil
}

func natsTLSOptions(asksForTLS bool) []nats.Option {
	if !asksForTLS {
		return nil
	}
	return []nats.Option{func(options *nats.Options) error {
		options.TLSConfig = tlspolicy.EnforceThirdParty(options.TLSConfig)
		return nil
	}}
}

func natsURLAsksForTLS(url string) bool {
	for server := range strings.SplitSeq(url, ",") {
		scheme, _, found := strings.Cut(strings.TrimSpace(server), "://")
		if found && (strings.EqualFold(scheme, "tls") || strings.EqualFold(scheme, "wss")) {
			return true
		}
	}
	return false
}
