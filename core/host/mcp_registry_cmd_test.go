package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const knownMCPSecret = "known-secret-406-value"

func mcpTestRegistry(t *testing.T, probe mcpProbe) (map[string]contracts.Cmd, *state.State) {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	cmds := make(map[string]contracts.Cmd)
	for _, cmd := range mcpRegistryVerbs(clitext.NewMessages(), func() i18n.Language { return i18n.English }, store, probe) {
		cmds[cmd.Path[1]] = cmd
	}
	return cmds, store
}

func runMCP(t *testing.T, cmds map[string]contracts.Cmd, verb string, args map[string]string) (string, error) {
	t.Helper()
	res, err := cmds[verb].Run(context.Background(), contracts.Input{Args: args})
	if err != nil {
		return "", err
	}
	text, ok := res.Data().(string)
	if !ok {
		return "", errors.New("the command returned no text")
	}
	return text, nil
}

func fakeProbe(stderr string, measured bool) mcpProbe {
	return func(context.Context, agent.MCPServer) mcpweight.Result {
		if measured {
			return mcpweight.Result{Name: "docs", Transport: "stdio", Measured: true}
		}
		return mcpweight.Result{Name: "docs", Transport: "stdio", Cause: mcpweight.CauseExited, Stderr: stderr}
	}
}

func TestMCPEnvValuesNeverReachListOrRestartOutput(t *testing.T) {
	cmds, _ := mcpTestRegistry(t, fakeProbe("starting\nlast line with "+knownMCPSecret, false))
	env := `{"TOKEN":"` + knownMCPSecret + `"}`
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp", paramMCPEnv: env}); err != nil {
		t.Fatal(err)
	}
	list, err := runMCP(t, cmds, verbMCPList, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(list, knownMCPSecret) || !strings.Contains(list, "TOKEN") {
		t.Fatalf("list = %q, want the variable name and never its value", list)
	}
	restarted, err := runMCP(t, cmds, verbMCPRestart, map[string]string{paramName: "docs"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(restarted, knownMCPSecret) {
		t.Fatalf("restart output leaked the value: %q", restarted)
	}
	list, err = runMCP(t, cmds, verbMCPList, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(list, knownMCPSecret) || !strings.Contains(list, "***") || !strings.Contains(list, "last line with ***") {
		t.Fatalf("journal = %q, want the failure line with the value masked", list)
	}
}

func TestMCPImportKeepsEnvValuesOutOfItsOutput(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	file := filepath.Join(t.TempDir(), "mcp.json")
	body := `{"mcpServers":{"docs":{"command":"docs-mcp","env":{"TOKEN":"` + knownMCPSecret + `"}}}}`
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := runMCP(t, cmds, verbMCPImport, map[string]string{paramMCPFrom: file})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, knownMCPSecret) {
		t.Fatalf("import output leaked the value: %q", out)
	}
	if got, ok := store.FindMCPServer("docs"); !ok || got.Env["TOKEN"] != knownMCPSecret {
		t.Fatalf("the imported server must keep its value in the registry, got %+v", got)
	}
}

func TestMCPAddRefusesAnUnsupportedTransportWithATypedError(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	_, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "ws", paramMCPURL: "wss://x", paramMCPTrans: "websocket"})
	if err == nil || !strings.Contains(err.Error(), "websocket") {
		t.Fatalf("add with websocket transport = %v, want a refusal naming the transport", err)
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("a refused server must not be registered")
	}
}

func TestMCPCommandsRefuseUnknownAndDuplicateNames(t *testing.T) {
	cmds, _ := mcpTestRegistry(t, fakeProbe("", false))
	if _, err := runMCP(t, cmds, verbMCPRemove, map[string]string{paramName: "ghost"}); err == nil {
		t.Fatal("remove of an unknown server must fail")
	}
	if _, err := runMCP(t, cmds, verbMCPRestart, map[string]string{paramName: "ghost"}); err == nil {
		t.Fatal("restart of an unknown server must fail")
	}
	args := map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp"}
	if _, err := runMCP(t, cmds, verbMCPAdd, args); err != nil {
		t.Fatal(err)
	}
	if _, err := runMCP(t, cmds, verbMCPAdd, args); err == nil {
		t.Fatal("a second add of the same name must fail")
	}
}

func TestMCPRestartMarksAConnectedServer(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", true))
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp"}); err != nil {
		t.Fatal(err)
	}
	if _, err := runMCP(t, cmds, verbMCPRestart, map[string]string{paramName: "docs"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.FindMCPServer("docs"); got.Status != state.MCPConnected || got.Cause != "" || got.Journal != "" {
		t.Fatalf("server = %+v, want connected with no failure left over", got)
	}
}
