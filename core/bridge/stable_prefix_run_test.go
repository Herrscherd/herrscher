package bridge

import (
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

type promptRecorder struct {
	prompts chan contracts.Prompt
}

func (b *promptRecorder) Respond(_ context.Context, prompt contracts.Prompt, _ func(contracts.BackendEvent)) (string, error) {
	b.prompts <- prompt
	return "ok", nil
}

func (*promptRecorder) Close() error { return nil }

const runCapabilities = "  session: list"

func TestStablePrefixOptionReachesTheBackendPromptThroughRun(t *testing.T) {
	cases := map[string]struct {
		stable bool
		check  func(t *testing.T, got string)
	}{
		"off keeps memory first": {
			stable: false,
			check: func(t *testing.T, got string) {
				t.Helper()
				if !strings.HasPrefix(got, "MEM ONE") {
					t.Fatalf("prompt context = %q, want the memory first with the option off", got)
				}
			},
		},
		"on leads with the stable blocks": {
			stable: true,
			check: func(t *testing.T, got string) {
				t.Helper()
				if !strings.HasPrefix(got, capabilitiesBlock(newBridgeMessages(testLogger()), i18n.English, runCapabilities)) || !strings.HasSuffix(got, "MEM ONE") {
					t.Fatalf("prompt context = %q, want the capabilities first and the memory last with the option on", got)
				}
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := runPromptContext(t, tc.stable)
			tc.check(t, got)
		})
	}
}

func drainUntilClosed(conn net.Conn) {
	buf := make([]byte, 4096)
	for {
		if _, err := conn.Read(buf); err != nil {
			return
		}
	}
}

func runPromptContext(t *testing.T, stable bool) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "hub.sock")
	ln, err := (&net.ListenConfig{}).Listen(ctx, "unix", path)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer closeAndWarn(testLogger(), ln)
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr == nil {
			accepted <- conn
		}
	}()

	backend := &promptRecorder{prompts: make(chan contracts.Prompt, 4)}
	opts := Options{
		HubSocket:    path,
		ApprovalWait: time.Second,
		Channel:      "test",
		Capabilities: runCapabilities,
		StablePrefix: stable,
	}
	runErr := make(chan error, 1)
	go func() {
		runErr <- Run(ctx, func(string) (contracts.Backend, error) { return backend, nil }, stubMemory{recall: "MEM ONE"}, opts)
	}()

	var conn net.Conn
	select {
	case conn = <-accepted:
	case <-ctx.Done():
		t.Fatal("the bridge never dialled the hub socket")
	}
	defer closeAndWarn(testLogger(), conn)
	go drainUntilClosed(conn)
	line, err := json.Marshal(contracts.Event{T: eventwire.EventInput, Text: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(append(line, '\n')); err != nil {
		t.Fatalf("write input event: %v", err)
	}

	var prompt contracts.Prompt
	select {
	case prompt = <-backend.prompts:
	case <-ctx.Done():
		t.Fatal("the backend never received a prompt through Run")
	}
	unix, ok := conn.(*net.UnixConn)
	if !ok {
		t.Fatalf("accepted connection is %T, want *net.UnixConn", conn)
	}
	if err := unix.CloseWrite(); err != nil {
		t.Fatalf("close write: %v", err)
	}
	if err := <-runErr; err != nil {
		t.Fatalf("Run: %v", err)
	}
	return prompt.Context
}
