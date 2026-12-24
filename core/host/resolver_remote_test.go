package host

import (
	"context"
	"net"
	"testing"
	"time"

	natsserver "github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"google.golang.org/grpc"

	contracts "github.com/Herrscherd/herrscher-contracts"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func TestResolverRemoteMemoryDials(t *testing.T) {
	srv, err := natsserver.NewServer(&natsserver.Options{Host: "127.0.0.1", Port: -1})
	if err != nil {
		t.Fatalf("nats server: %v", err)
	}
	go srv.Start()
	if !srv.ReadyForConnections(2 * time.Second) {
		t.Fatal("nats not ready")
	}
	t.Cleanup(srv.Shutdown)

	lis, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	gs := grpc.NewServer()
	serveSkeleton(t, gs, func(r *transport.PluginRouter) error { return transport.RegisterMemorySkeleton(r, recordingMem{}) })
	go func() { obs.LogCleanup(gs.Serve(lis)) }()
	t.Cleanup(gs.Stop)

	nc, err := nats.Connect(srv.ClientURL())
	if err != nil {
		t.Fatalf("nats connect: %v", err)
	}
	t.Cleanup(nc.Close)
	key := testAnnounceKey(t)
	ann := transport.Announcement{
		Manifest:   contracts.Manifest{Kind: "sqlite", Category: contracts.CategoryMemory},
		GrpcAddr:   lis.Addr().String(),
		InstanceID: "memory-0",
	}
	stop := make(chan struct{})
	tick := pollEvery(t, 100*time.Millisecond)
	go func() {
		for {
			obs.LogCleanup(transport.Announce(nc, ann, key))
			select {
			case <-stop:
				return
			case <-tick:
			}
		}
	}()
	t.Cleanup(func() { close(stop) })

	r := NewResolver(clitext.NewMessages(), categorySet(contracts.CategoryMemory), srv.ClientURL())
	r.SetAnnounceKey(key)
	mem, _, err := r.Memory(context.Background(),
		[]contracts.Plugin{{
			Manifest: contracts.Manifest{Category: contracts.CategoryMemory},
			Memory:   func(context.Context, contracts.PluginConfig) (contracts.Memory, error) { return &stubMem{}, nil },
		}},
		func(string) string { return "" })
	if err != nil {
		t.Fatalf("remote resolve: %v", err)
	}
	if err := mem.Record(context.Background(), contracts.Node{Key: "k"}); err != nil {
		t.Fatalf("proxy Record over remote: %v", err)
	}
}

type recordingMem struct{ contracts.Memory }

func (recordingMem) Record(context.Context, contracts.Node) error { return nil }
func (recordingMem) Close() error                                 { return nil }

func TestResolverRemoteOrchestratorDials(t *testing.T) {
	srv, err := natsserver.NewServer(&natsserver.Options{Host: "127.0.0.1", Port: -1})
	if err != nil {
		t.Fatalf("nats server: %v", err)
	}
	go srv.Start()
	if !srv.ReadyForConnections(2 * time.Second) {
		t.Fatal("nats not ready")
	}
	t.Cleanup(srv.Shutdown)

	lis, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	gs := grpc.NewServer()
	serveSkeleton(t, gs, func(r *transport.PluginRouter) error {
		return transport.RegisterOrchestratorSkeleton(r, recordingOrch{})
	})
	go func() { obs.LogCleanup(gs.Serve(lis)) }()
	t.Cleanup(gs.Stop)

	nc, err := nats.Connect(srv.ClientURL())
	if err != nil {
		t.Fatalf("nats connect: %v", err)
	}
	t.Cleanup(nc.Close)
	key := testAnnounceKey(t)
	ann := transport.Announcement{
		Manifest:   contracts.Manifest{Kind: "basic", Category: contracts.CategoryOrchestrator},
		GrpcAddr:   lis.Addr().String(),
		InstanceID: "orchestrator-0",
	}
	stop := make(chan struct{})
	tick := pollEvery(t, 100*time.Millisecond)
	go func() {
		for {
			obs.LogCleanup(transport.Announce(nc, ann, key))
			select {
			case <-stop:
				return
			case <-tick:
			}
		}
	}()
	t.Cleanup(func() { close(stop) })

	r := NewResolver(clitext.NewMessages(), categorySet(contracts.CategoryOrchestrator), srv.ClientURL())
	r.SetAnnounceKey(key)
	orch, _, err := r.Orchestrator(context.Background(),
		[]contracts.Plugin{{
			Manifest: contracts.Manifest{Category: contracts.CategoryOrchestrator},
			Orchestrator: func(context.Context, contracts.PluginConfig, contracts.Memory) (contracts.Orchestrator, error) {
				return &recordingOrch{}, nil
			},
		}})
	if err != nil {
		t.Fatalf("remote resolve: %v", err)
	}
	if got := orch.Context(context.Background()); got != "remote-context" {
		t.Fatalf("Context over remote = %q, want %q", got, "remote-context")
	}
	if err := orch.Observe(context.Background(), contracts.Prompt{Author: "u", Content: "hi"}, "ok"); err != nil {
		t.Fatalf("proxy Observe over remote: %v", err)
	}
}

type recordingOrch struct{ contracts.Orchestrator }

func (recordingOrch) Context(context.Context) string                          { return "remote-context" }
func (recordingOrch) Observe(context.Context, contracts.Prompt, string) error { return nil }
func (recordingOrch) Consolidate(context.Context) error                       { return nil }
func (recordingOrch) Close() error                                            { return nil }

func TestResolverRemoteBackendStreamsTurn(t *testing.T) {
	srv, err := natsserver.NewServer(&natsserver.Options{Host: "127.0.0.1", Port: -1})
	if err != nil {
		t.Fatalf("nats server: %v", err)
	}
	go srv.Start()
	if !srv.ReadyForConnections(2 * time.Second) {
		t.Fatal("nats not ready")
	}
	t.Cleanup(srv.Shutdown)

	lis, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	gs := grpc.NewServer()
	transport.RegisterBackendSkeleton(gs, streamingBackend{})
	go func() { obs.LogCleanup(gs.Serve(lis)) }()
	t.Cleanup(gs.Stop)

	nc, err := nats.Connect(srv.ClientURL())
	if err != nil {
		t.Fatalf("nats connect: %v", err)
	}
	t.Cleanup(nc.Close)
	key := testAnnounceKey(t)
	ann := transport.Announcement{
		Manifest:   contracts.Manifest{Kind: "banyan", Category: contracts.CategoryBackend},
		GrpcAddr:   lis.Addr().String(),
		InstanceID: "backend-0",
	}
	stop := make(chan struct{})
	tick := pollEvery(t, 100*time.Millisecond)
	go func() {
		for {
			obs.LogCleanup(transport.Announce(nc, ann, key))
			select {
			case <-stop:
				return
			case <-tick:
			}
		}
	}()
	t.Cleanup(func() { close(stop) })

	r := NewResolver(clitext.NewMessages(), categorySet(contracts.CategoryBackend), srv.ClientURL())
	r.SetAnnounceKey(key)
	be, _, err := r.Backend(context.Background(),
		[]contracts.Plugin{{
			Manifest: contracts.Manifest{Category: contracts.CategoryBackend},
			Backend: func(context.Context, contracts.PluginConfig) (contracts.Backend, error) {
				return &streamingBackend{}, nil
			},
		}})
	if err != nil {
		t.Fatalf("remote resolve: %v", err)
	}

	var kinds []string
	reply, err := be.Respond(context.Background(), contracts.Prompt{Content: "hi"},
		func(e contracts.BackendEvent) { kinds = append(kinds, e.Kind) })
	if err != nil {
		t.Fatalf("remote Respond: %v", err)
	}
	if reply != "done reply" {
		t.Fatalf("reply = %q, want %q", reply, "done reply")
	}
	if want := []string{"tool", "text", "result"}; !equalStrings(kinds, want) {
		t.Fatalf("event kinds = %v, want %v (in order)", kinds, want)
	}
}

type streamingBackend struct{ contracts.Backend }

func (streamingBackend) Respond(_ context.Context, _ contracts.Prompt, onEvent func(contracts.BackendEvent)) (string, error) {
	onEvent(contracts.BackendEvent{Kind: "tool", Tool: "Read"})
	onEvent(contracts.BackendEvent{Kind: "text", Detail: "thinking"})
	onEvent(contracts.BackendEvent{Kind: "result", Cost: 0.01})
	return "done reply", nil
}
func (streamingBackend) Close() error { return nil }

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func serveSkeleton(t *testing.T, server *grpc.Server, registerSkeleton func(*transport.PluginRouter) error) {
	t.Helper()
	router, err := transport.NewPluginRouter(server)
	if err != nil {
		t.Fatalf("new plugin router: %v", err)
	}
	if err := registerSkeleton(router); err != nil {
		t.Fatalf("register skeleton: %v", err)
	}
}

func testAnnounceKey(t *testing.T) transport.AnnounceKey {
	t.Helper()
	key, err := transport.ParseAnnounceKey([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatalf("announce key: %v", err)
	}
	return key
}
