package main

import (
	"context"
	"flag"
	"log/slog"
	"net"
	"os"
	"time"

	"github.com/nats-io/nats.go"
	"google.golang.org/grpc"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/localized"
)

func memoryAnnouncement(manifest contracts.Manifest, mem contracts.Memory, addr, instanceID string) transport.Announcement {
	return transport.Announcement{
		Kind:       manifest.Kind,
		Category:   contracts.CategoryMemory,
		GrpcAddr:   addr,
		InstanceID: instanceID,
		Memory:     transport.MemoryCapabilitiesOf(mem),
	}
}

func newPluginServer(messages *clitext.Messages, lang i18n.Language, tlsCfg transport.TLSConfig) (*grpc.Server, error) {
	if !tlsCfg.Enabled() {
		return grpc.NewServer(), nil
	}
	creds, err := tlsCfg.ServerCredentials()
	if err != nil {
		return nil, renderCaused(messages, lang, err, clitext.PluginHostFailed, clitext.Params{})
	}
	return grpc.NewServer(grpc.Creds(creds)), nil
}

func announceEvery(ctx context.Context, conn *nats.Conn, ann transport.Announcement, key transport.AnnounceKey) {
	ticker := time.NewTicker(announceInterval)
	defer ticker.Stop()
	for {
		if err := transport.Announce(conn, ann, key); err != nil {
			slog.Warn("announce plugin", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func pluginHostNATSURL(flagged string) string {
	if flagged != "" {
		return flagged
	}
	if url := os.Getenv("HERRSCHER_NATS"); url != "" {
		return url
	}
	return nats.DefaultURL
}

func runPluginHost(ctx context.Context, messages *clitext.Messages, args []string) error {
	lang := clitext.ClientLanguage()
	translator := messages.For(lang)
	flags := flag.NewFlagSet("plugin-host", flag.ContinueOnError)
	natsURL := flags.String("nats", "", translator.Text(clitext.PluginHostFlagNATS, nil))
	instanceID := flags.String("instance", "", translator.Text(clitext.PluginHostFlagInstance, nil))
	if err := translator.Err(); err != nil {
		return err
	}
	if err := flags.Parse(args); err != nil {
		return err
	}

	tlsCfg := host.RemoteTLSFromEnv()
	if err := tlsCfg.Validate(); err != nil {
		return renderCaused(messages, lang, localized.CauseError(host.LocalizeError(messages, lang, err).Error()), clitext.PluginHostFailed, nil)
	}

	host.CaptureAnnounceKey()
	announceKey, err := announceKeyFromSecret(host.AnnounceKeySecret(), messages)
	if err != nil {
		return renderCaused(messages, lang, err, clitext.PluginHostFailed, clitext.Params{})
	}

	return hostMemory(ctx, messages, lang, memoryService{
		instanceID:  *instanceID,
		natsURL:     pluginHostNATSURL(*natsURL),
		announceKey: announceKey,
		tls:         tlsCfg,
	})
}

type memoryService struct {
	instanceID  string
	natsURL     string
	announceKey transport.AnnounceKey
	tls         transport.TLSConfig
}

func hostMemory(ctx context.Context, messages *clitext.Messages, lang i18n.Language, service memoryService) error {
	mem, manifest, err := host.BuildFirstMemoryWithManifest(ctx, messages)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := mem.Close(); closeErr != nil {
			slog.Error("close hosted memory", "err", closeErr)
		}
	}()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	lis, err := (&net.ListenConfig{}).Listen(ctx, "tcp", bindAddr())
	if err != nil {
		return err
	}
	server, err := newPluginServer(messages, lang, service.tls)
	if err != nil {
		return err
	}
	if serveErr := serveMemory(server, mem); serveErr != nil {
		return serveErr
	}

	conn, err := host.ConnectNATS(service.natsURL)
	if err != nil {
		return err
	}
	defer conn.Close()

	go announceEvery(ctx, conn, memoryAnnouncement(manifest, mem, lis.Addr().String(), service.instanceID), service.announceKey)
	go func() { <-ctx.Done(); server.GracefulStop() }()
	return server.Serve(lis)
}

func serveMemory(server *grpc.Server, mem contracts.Memory) error {
	router, err := transport.NewPluginRouter(server)
	if err != nil {
		return err
	}
	return transport.RegisterMemorySkeleton(router, mem)
}
