package manage

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
)

func TestMsgLogsAMessageThatFailsToRender(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	text := msg(testMessages(), clitext.Key("cli.nowhere"), nil)

	if text != "cli.nowhere" {
		t.Fatalf("msg on an undeclared key = %q, want the key itself", text)
	}
	if !strings.Contains(logs.String(), "render message") || !strings.Contains(logs.String(), "cli.nowhere") {
		t.Fatalf("msg did not log the failure: %q", logs.String())
	}
}

func TestWritingPluginRowsRendersEveryRow(t *testing.T) {
	rows := versionRows(200)
	messages := testMessages()
	pinned := messages.For(config.ClientLanguage()).Text(clitext.ManagePinnedTag, nil)
	var want strings.Builder
	for _, row := range rows {
		pin := ""
		if row.Pinned {
			pin = "  " + pinned
		}
		fmt.Fprintf(&want, "%s  %s  %s%s\n", row.Module, row.Installed, row.Latest, pin)
	}
	var out bytes.Buffer
	if err := writePluginRows(messages, &out, rows); err != nil {
		t.Fatal(err)
	}
	if out.String() != want.String() {
		t.Fatalf("writePluginRows rendered %d bytes, want %d bytes of the same rows", out.Len(), want.Len())
	}
}

func versionRows(n int) []PluginVersion {
	rows := make([]PluginVersion, n)
	for i := range rows {
		rows[i] = PluginVersion{Module: fmt.Sprintf("example.com/m%d", i), Installed: "v1.0.0", Latest: "v1.1.0", Pinned: i%2 == 0}
	}
	return rows
}

func testMessages() *clitext.Messages {
	return clitext.NewMessages()
}
