package main

import (
	"errors"
	"log/slog"
	"os"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
)

var errAnnounceKeyUnset = errors.New("HERRSCHER_ANNOUNCE_KEY is unset: the remote transport needs it to authenticate announcements")

func announceKeyFromEnv(messages *clitext.Messages) (transport.AnnounceKey, error) {
	secret := strings.TrimSpace(host.AnnounceKeySecret())
	if secret == "" {
		return transport.AnnounceKey{}, messages.Failure(clitext.ClientLanguage(), errAnnounceKeyUnset, clitext.TransportAnnounceKeyUnset, nil)
	}
	key, err := transport.ParseAnnounceKey([]byte(secret))
	if err != nil {
		return transport.AnnounceKey{}, messages.Failure(clitext.ClientLanguage(), err, clitext.TransportAnnounceKeyInvalid, clitext.Params{clitext.ParamErr: err.Error()})
	}
	return key, nil
}

func remoteCategories() map[contracts.Category]bool {
	out := make(map[contracts.Category]bool)
	for _, category := range strings.Split(os.Getenv("HERRSCHER_REMOTE"), ",") {
		category = strings.TrimSpace(category)
		if category != "" {
			out[contracts.Category(category)] = true
		}
	}
	return out
}

func tlsConfigFromEnv() transport.TLSConfig {
	return host.RemoteTLSFromEnv()
}

func bindAddr() string {
	if a := strings.TrimSpace(os.Getenv("HERRSCHER_BIND")); a != "" {
		return a
	}
	return "127.0.0.1:0"
}

func newResolver(messages *clitext.Messages, hostMessages *host.Messages, log *slog.Logger) (*host.Resolver, error) {
	categories := remoteCategories()
	resolver, err := host.NewResolverWithTLS(hostMessages, categories, os.Getenv("HERRSCHER_NATS"), tlsConfigFromEnv())
	if err != nil {
		return nil, err
	}
	resolver.SetLogger(log)
	if len(categories) == 0 {
		return resolver, nil
	}
	key, err := announceKeyFromEnv(messages)
	if err != nil {
		return nil, err
	}
	resolver.SetAnnounceKey(key)
	return resolver, nil
}
