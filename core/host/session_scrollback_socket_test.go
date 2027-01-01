package host

import (
	"context"
	"encoding/json"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
)

type registryDispatcher struct {
	reg *cli.Registry
}

func (d registryDispatcher) Dispatch(ctx context.Context, argv []string) (string, error) {
	return dispatchText(ctx, d.reg, argv)
}

func TestSocketRequestInFrenchGetsTheRealScrollbackVerbInFrench(t *testing.T) {
	partDir := interruptedTurnTranscript(t)
	reg := cli.NewRegistry(clitext.NewMessages())
	shown := sessioncmd.BoardCommands(testSessionLeafNames(), sessioncmd.BoardNeeds{Language: fixedLanguageSource(i18n.English), Infos: testInfos(nil, partDir)})
	if err := mountSessionFamily(reg, shown...); err != nil {
		t.Fatal(err)
	}
	path := testSocketPath(t, "cmd.sock")
	layout := isolatedRuntimeDir(t)
	daemontest.Serve(t, layout, path, registryDispatcher{reg: reg})

	resp := daemontest.Send(t, layout, path, protocol.CommandRequest{Argv: []string{"session", "scrollback", "--name", "main"}, Lang: "fr"})
	if resp.Err != nil {
		t.Fatalf("session scrollback over the socket failed: %s", *resp.Err)
	}
	if resp.Ok == nil {
		t.Fatal("session scrollback over the socket returned no output")
	}
	var lines []gateway.ScrollbackLine
	if err := json.Unmarshal([]byte(*resp.Ok), &lines); err != nil {
		t.Fatalf("session scrollback JSON: %v", err)
	}
	want, err := contracts.NewRenderer().Render(i18n.French, contracts.Notice{Code: contracts.CodeTurnInterrupted})
	if err != nil {
		t.Fatalf("contracts render: %v", err)
	}
	if len(lines) != 2 || lines[1].Text != want {
		t.Fatalf("scrollback over the socket = %s, want the interruption in French %q", *resp.Ok, want)
	}
}
