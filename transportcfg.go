package main

import (
	"errors"
	"log/slog"
	"os"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/startupsecret"
)

const remoteMemory = "memory"

var (
	errAnnounceKeyUnset  = errors.New("HERRSCHER_ANNOUNCE_KEY is unset: the remote transport needs it to authenticate announcements")
	errRemoteUnsupported = errors.New("HERRSCHER_REMOTE accepts only memory")
)

func announceKeyFromSecret(secret string, messages *clitext.Messages) (transport.AnnounceKey, error) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return transport.AnnounceKey{}, messages.Failure(clitext.ClientLanguage(), errAnnounceKeyUnset, clitext.TransportAnnounceKeyUnset, nil)
	}
	key, err := transport.ParseAnnounceKey([]byte(secret))
	if err != nil {
		return transport.AnnounceKey{}, messages.CausedFailure(clitext.ClientLanguage(), err, clitext.TransportAnnounceKeyInvalid, clitext.Params{})
	}
	return key, nil
}

func memoryIsRemote(messages *clitext.Messages, lang i18n.Language) (bool, error) {
	switch remote := strings.TrimSpace(os.Getenv("HERRSCHER_REMOTE")); remote {
	case "":
		return false, nil
	case remoteMemory:
		return true, nil
	default:
		return false, messages.Failure(lang, errRemoteUnsupported, clitext.TransportRemoteUnsupported, clitext.Params{clitext.ParamValue: remote})
	}
}

func servedRemoteMemory(messages *clitext.Messages, lang i18n.Language) (*host.RemoteMemory, error) {
	remote, err := memoryIsRemote(messages, lang)
	if err != nil || !remote {
		return nil, err
	}
	resolver, err := newResolver(messages, slog.Default(), startupsecret.AnnounceKey.Value(startupsecret.AnnounceKeyVar))
	if err != nil {
		return nil, err
	}
	return host.NewRemoteMemory(messages, func() (*host.Resolver, error) { return resolver, nil }), nil
}

func commandRemoteMemory(messages *clitext.Messages, lang i18n.Language) *host.RemoteMemory {
	remote, err := memoryIsRemote(messages, lang)
	if err == nil && !remote {
		return nil
	}
	return host.NewRemoteMemory(messages, func() (*host.Resolver, error) {
		return newResolver(messages, slog.New(slog.DiscardHandler), startupsecret.AnnounceKey.Value(startupsecret.AnnounceKeyVar))
	})
}

func memoryInstance() string {
	return strings.TrimSpace(os.Getenv("HERRSCHER_MEMORY_INSTANCE"))
}

func bindAddr() string {
	if a := strings.TrimSpace(os.Getenv("HERRSCHER_BIND")); a != "" {
		return a
	}
	return "127.0.0.1:0"
}

func newResolver(messages *clitext.Messages, log *slog.Logger, announceSecret string) (*host.Resolver, error) {
	remote, err := memoryIsRemote(messages, clitext.ClientLanguage())
	if err != nil {
		return nil, err
	}
	resolver, err := host.NewResolverWithTLS(messages, remote, os.Getenv("HERRSCHER_NATS"), host.RemoteTLSFromEnv())
	if err != nil {
		return nil, err
	}
	resolver.SetLogger(log)
	resolver.SetMemoryInstance(memoryInstance())
	if !remote {
		return resolver, nil
	}
	key, err := announceKeyFromSecret(announceSecret, messages)
	if err != nil {
		return nil, err
	}
	resolver.SetAnnounceKey(key)
	return resolver, nil
}
