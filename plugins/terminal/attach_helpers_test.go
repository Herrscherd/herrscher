package terminal

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/attach"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
)

func testLang() i18n.Language { return i18n.English }

func testMessages() *clitext.Messages { return clitext.NewMessages() }

func closeQuietly(c io.Closer) {
	if err := c.Close(); err != nil {
		slog.Debug("close", "err", err)
	}
}

func mustMarshal(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func testRuntime(t *testing.T) host.RuntimeLayout {
	t.Helper()
	root := isolatedRuntimeRoot(t)
	layout, err := host.RuntimeAt(root)
	if err != nil {
		t.Fatal(err)
	}
	return layout
}

func testRequest(layout host.RuntimeLayout, instance string) attach.Request {
	return attach.Request{
		Layout:       layout,
		Instance:     instance,
		Messages:     testMessages(),
		HostMessages: host.NewMessages(),
		Log:          slog.New(slog.DiscardHandler),
		Launch:       testLaunch,
	}
}

func testLaunch(_ context.Context, name string) []string {
	return []string{verbSession, "create", argName, name, "--terminal_only"}
}

func isolatedRuntimeRoot(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(os.TempDir(), "hs"+strconv.FormatInt(time.Now().UnixNano(), 10))
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	return dir
}
