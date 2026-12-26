package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"os"
	"strconv"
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

var (
	errUnsupportedCategory  = errors.New("unsupported category")
	errNoSkeleton           = errors.New("has no skeleton")
	errNoOrchestratorPlugin = errors.New("no orchestrator plugin registered")
	errNoBackendPlugin      = errors.New("no backend plugin registered")
)

type hostedPlugin struct {
	manifest  contracts.Manifest
	memory    transport.MemoryCapabilities
	register  func(*grpc.Server) error
	closeReal func() error
}

func (p hostedPlugin) announcement(addr, instanceID string) transport.Announcement {
	return transport.Announcement{
		Kind:       p.manifest.Kind,
		Category:   p.manifest.Category,
		GrpcAddr:   addr,
		InstanceID: instanceID,
		Memory:     p.memory,
	}
}

func hostPlugin(ctx context.Context, messages *clitext.Messages, lang i18n.Language, category contracts.Category) (hostedPlugin, error) {
	switch category {
	case contracts.CategoryMemory:
		impl, manifest, err := firstMemory(ctx, messages)
		if err != nil {
			return hostedPlugin{}, err
		}
		return hostedPlugin{
			manifest: manifest,
			memory:   transport.MemoryCapabilitiesOf(impl),
			register: func(s *grpc.Server) error {
				return registerOnRouter(s, func(r *transport.PluginRouter) error { return transport.RegisterMemorySkeleton(r, impl) })
			},
			closeReal: func() error { return impl.Close() },
		}, nil
	case contracts.CategoryOrchestrator:
		impl, manifest, err := firstOrchestrator(ctx, messages, lang)
		if err != nil {
			return hostedPlugin{}, err
		}
		return hostedPlugin{
			manifest: manifest,
			register: func(s *grpc.Server) error {
				return registerOnRouter(s, func(r *transport.PluginRouter) error { return transport.RegisterOrchestratorSkeleton(r, impl) })
			},
			closeReal: func() error { return impl.Close() },
		}, nil
	case contracts.CategoryBackend:
		impl, manifest, err := firstBackend(ctx, messages, lang)
		if err != nil {
			return hostedPlugin{}, err
		}
		return hostedPlugin{
			manifest:  manifest,
			register:  func(s *grpc.Server) error { transport.RegisterBackendSkeleton(s, impl); return nil },
			closeReal: func() error { return impl.Close() },
		}, nil
	case contracts.CategoryGateway, contracts.CategorySkills, contracts.CategoryExtractor, contracts.CategoryCompactor, contracts.CategoryForge, contracts.CategoryConnector:
		return hostedPlugin{}, noSkeletonError(messages, lang, category)
	}
	return hostedPlugin{}, noSkeletonError(messages, lang, category)
}

func noSkeletonError(messages *clitext.Messages, lang i18n.Language, category contracts.Category) error {
	return renderError(messages, lang, errNoSkeleton, clitext.PluginHostNoSkeleton, clitext.Params{clitext.ParamCategory: strconv.Quote(string(category))})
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
	category := flags.String("category", "", translator.Text(clitext.PluginHostFlagCategory, clitext.Params{clitext.ParamChoices: clitext.Choices{string(contracts.CategoryMemory), string(contracts.CategoryOrchestrator), string(contracts.CategoryBackend)}}))
	natsURL := flags.String("nats", "", translator.Text(clitext.PluginHostFlagNATS, nil))
	instanceID := flags.String("instance", "", translator.Text(clitext.PluginHostFlagInstance, nil))
	if err := translator.Err(); err != nil {
		return err
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if !host.SupportedRemoteCategory(contracts.Category(*category)) {
		return renderError(messages, lang, errUnsupportedCategory, clitext.PluginHostUnsupported, clitext.Params{clitext.ParamCategory: strconv.Quote(*category)})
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

	return servePlugin(ctx, messages, lang, pluginService{
		category:    contracts.Category(*category),
		instanceID:  *instanceID,
		natsURL:     pluginHostNATSURL(*natsURL),
		announceKey: announceKey,
		tls:         tlsCfg,
	})
}

type pluginService struct {
	category    contracts.Category
	instanceID  string
	natsURL     string
	announceKey transport.AnnounceKey
	tls         transport.TLSConfig
}

func servePlugin(ctx context.Context, messages *clitext.Messages, lang i18n.Language, service pluginService) error {
	hosted, err := hostPlugin(ctx, messages, lang, service.category)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := hosted.closeReal(); closeErr != nil {
			slog.Error("close hosted plugin", "err", closeErr)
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
	if regErr := hosted.register(server); regErr != nil {
		return regErr
	}

	conn, err := host.ConnectNATS(service.natsURL)
	if err != nil {
		return err
	}
	defer conn.Close()

	go announceEvery(ctx, conn, hosted.announcement(lis.Addr().String(), service.instanceID), service.announceKey)
	go func() { <-ctx.Done(); server.GracefulStop() }()
	return server.Serve(lis)
}

func firstMemory(ctx context.Context, messages *clitext.Messages) (contracts.Memory, contracts.Manifest, error) {
	return host.BuildFirstMemoryWithManifest(ctx, messages)
}

func firstOrchestrator(ctx context.Context, messages *clitext.Messages, lang i18n.Language) (contracts.Orchestrator, contracts.Manifest, error) {
	orchestrators := contracts.Default.Orchestrators()
	for i := range orchestrators {
		plugin := &orchestrators[i]
		if plugin.Orchestrator == nil {
			continue
		}
		cfg, err := contracts.Resolve(plugin.Manifest.Config, os.Getenv)
		if err != nil {
			return nil, contracts.Manifest{}, renderCaused(messages, lang, err, clitext.PluginHostOrchestrator, clitext.Params{})
		}
		orch, err := plugin.Orchestrator(ctx, cfg, nil)
		if err != nil {
			return nil, contracts.Manifest{}, renderCaused(messages, lang, err, clitext.PluginHostOrchestrator, clitext.Params{})
		}
		return orch, plugin.Manifest, nil
	}
	return nil, contracts.Manifest{}, renderError(messages, lang, errNoOrchestratorPlugin, clitext.PluginHostNoOrchestrator, nil)
}

func firstBackend(ctx context.Context, messages *clitext.Messages, lang i18n.Language) (contracts.Backend, contracts.Manifest, error) {
	backends := contracts.Default.Backends()
	for i := range backends {
		plugin := &backends[i]
		if plugin.Backend == nil {
			continue
		}
		cfg, err := contracts.Resolve(plugin.Manifest.Config, os.Getenv)
		if err != nil {
			return nil, contracts.Manifest{}, renderCaused(messages, lang, err, clitext.PluginHostBackend, clitext.Params{})
		}
		backend, err := plugin.Backend(ctx, cfg)
		if err != nil {
			return nil, contracts.Manifest{}, renderCaused(messages, lang, err, clitext.PluginHostBackend, clitext.Params{})
		}
		return backend, plugin.Manifest, nil
	}
	return nil, contracts.Manifest{}, renderError(messages, lang, errNoBackendPlugin, clitext.PluginHostNoBackend, nil)
}

func registerOnRouter(server *grpc.Server, registerSkeleton func(*transport.PluginRouter) error) error {
	router, err := transport.NewPluginRouter(server)
	if err != nil {
		return err
	}
	return registerSkeleton(router)
}
