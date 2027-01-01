package host

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"github.com/Herrscherd/herrscher/core/outbox"
)

const outboundTestMaxBytes int64 = 1 << 20

type fileTakingGateway struct {
	fakeGateway

	names []string
}

func (g *fileTakingGateway) SendFiles(_ context.Context, _ contracts.Conversation, _ contracts.MessageID, _ string, files []contracts.OutboundFile) (contracts.MessageID, error) {
	for _, file := range files {
		g.names = append(g.names, file.Name)
	}
	return "", nil
}

func TestATurnSendsItsFilesToAGatewayThatTakesThem(t *testing.T) {
	root := t.TempDir()
	chatGateway := &fileTakingGateway{}
	d, capture := newCapturedDriver([]gateway.Gateway{chatGateway}, root)

	tapped, _ := capture.complete(t, d, contracts.Conversation{}, contracts.Event{Body: contracts.ReplyEvent{Text: "hello"}}, turnFrame(t, root))

	if !slices.Equal(chatGateway.names, []string{"a.png"}) || eventview.Of(tapped).Text != "hello" {
		t.Fatalf("the gateway took %q under the reply %q, want a.png under the bare reply", chatGateway.names, eventview.Of(tapped).Text)
	}
}

func turnFrame(t *testing.T, root string) contracts.TurnFilesEvent {
	t.Helper()
	dir, err := outbox.NewTurnDir(root, "chan")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "a.png")
	if err := os.WriteFile(path, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	return contracts.TurnFilesEvent{
		Dir:   dir,
		Files: []contracts.OutboundFile{{Path: path, Name: "a.png", ContentType: "image/png"}},
	}
}

func outboundNeeds(gateways []gateway.Gateway, root string) driverNeeds {
	gws := make([]plugin.GatewaySet, 0, len(gateways))
	for _, chatGateway := range gateways {
		gws = append(gws, plugin.GatewaySet{Gateway: gateway.Degrade(chatGateway)})
	}
	return driverNeeds{
		name:        "s1",
		following:   followedBy(gws...),
		files:       outfiles.NewBox(outfiles.Needs{Root: root, MaxBytes: outboundTestMaxBytes, Log: discardLogger()}),
		fileSenders: outfiles.SendersOf(gateways),
	}
}
