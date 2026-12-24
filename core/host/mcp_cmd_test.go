package host

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

const hostFakeMCPEnv = "HERRSCHER_HOST_FAKE_MCP"

type singleAgent struct {
	name string
	home string
}

func (s singleAgent) Get(name string) (agent.Agent, bool) {
	if name != s.name {
		return agent.Agent{}, false
	}
	return agent.Agent{Name: name, Home: s.home}, true
}

func (s singleAgent) List() ([]agent.Agent, error) {
	return []agent.Agent{{Name: s.name, Home: s.home}}, nil
}

func weightRegistry(t *testing.T, records ...mcp.Record) *state.State {
	t.Helper()
	useVaultState(t)
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddMCPServers(records); err != nil {
		t.Fatal(err)
	}
	return store
}

func useFor(t *testing.T, store *state.State, agentName string, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := store.SetMCPAgentUse(agentName, name, true); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHostFakeMCP(t *testing.T) {
	if os.Getenv(hostFakeMCPEnv) == "" {
		t.Skip("helper server of the mcp weight deep test, started only as a child process")
	}
	serveHostFakeMCP(os.Stdin, os.Stdout)
}

func serveHostFakeMCP(in io.Reader, out io.Writer) {
	scanner := bufio.NewScanner(in)
	encoder := json.NewEncoder(out)
	for scanner.Scan() {
		var request struct {
			ID     *int   `json:"id"`
			Method string `json:"method"`
		}
		if json.Unmarshal(scanner.Bytes(), &request) != nil || request.ID == nil {
			continue
		}
		if err := encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": *request.ID, "result": hostFakeMCPResult(request.Method)}); err != nil {
			return
		}
	}
}

func hostFakeMCPResult(method string) map[string]any {
	switch method {
	case "initialize":
		return map[string]any{
			"protocolVersion": "2025-06-18",
			"capabilities":    map[string]any{"tools": make(map[string]any)},
			"serverInfo":      map[string]any{"name": "host-fake", "version": "0"},
		}
	case "tools/list":
		return map[string]any{"tools": []map[string]any{{"name": "echo", "description": "echoes", "inputSchema": map[string]any{"type": "object"}}}}
	}
	return make(map[string]any)
}

func TestMCPWeightUnknownAgentFails(t *testing.T) {
	agents := singleAgent{name: "known", home: t.TempDir()}
	store := weightRegistry(t)
	_, err := mcpWeightOut(context.Background(), clitext.NewMessages(), testLanguage()(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "ghost"}, false)
	unknown, ok := errors.AsType[*UnknownError](err)
	if !ok || unknown.Kind != kindAgent || unknown.Name != "ghost" {
		t.Fatalf("mcpWeightOut(unknown agent) error = %v, want an UnknownError for the agent ghost", err)
	}
}

func TestMCPWeightWithoutServersReportsAnEmptyList(t *testing.T) {
	agents := singleAgent{name: "bare", home: t.TempDir()}
	store := weightRegistry(t)
	out, err := mcpWeightOut(context.Background(), clitext.NewMessages(), testLanguage()(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "bare"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if out != "[]" {
		t.Fatalf("report = %q, want an empty JSON list", out)
	}
}

func TestMCPWeightWithoutDeepDescribesEachServerWithoutStartingIt(t *testing.T) {
	store := weightRegistry(
		t,
		mcp.Record{Name: "local", Transport: transportStdio, Command: "/nonexistent/herrscher-mcp-cmd-test", Status: mcp.StatusPending},
		mcp.Record{Name: "remote", Transport: transportHTTP, URL: "https://example.invalid/mcp", Status: mcp.StatusPending},
	)
	useFor(t, store, "described", "local", "remote")
	agents := singleAgent{name: "described", home: t.TempDir()}
	out, err := mcpWeightOut(context.Background(), clitext.NewMessages(), testLanguage()(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "described"}, true)
	if err != nil {
		t.Fatal(err)
	}
	var results []mcpweight.Result
	if err := json.Unmarshal([]byte(out), &results); err != nil {
		t.Fatalf("report is not JSON: %v\n%s", err, out)
	}
	if len(results) != 2 {
		t.Fatalf("results = %+v, want two servers", results)
	}
	if results[0].Name != "local" || results[0].Measured || results[0].Cause != mcpweight.CauseNotStarted {
		t.Errorf("local = %+v, want a stdio server not started", results[0])
	}
	if results[1].Name != "remote" || results[1].Measured || results[1].Cause != mcpweight.CauseNotStdio {
		t.Errorf("remote = %+v, want a server not stdio", results[1])
	}
}

func TestMCPWeightDeepMeasuresTheServer(t *testing.T) {
	store := weightRegistry(t, mcp.Record{Name: "fake", Transport: transportStdio, Command: os.Args[0], Args: []string{"-test.run=^TestHostFakeMCP$"}, EnvKeys: []string{hostFakeMCPEnv}, Status: mcp.StatusPending})
	keeper := testKeeper(t)
	if err := mcpregistry.Store(t.Context(), keeper.Dir, "fake", map[string]string{hostFakeMCPEnv: "1"}); err != nil {
		t.Fatal(err)
	}
	useFor(t, store, "deep", "fake")
	agents := singleAgent{name: "deep", home: t.TempDir()}
	out, err := mcpWeightOut(context.Background(), clitext.NewMessages(), testLanguage()(), agents, mcpweight.NewMeasurer(), store, keeper, mcpWeightRequest{agent: "deep", deep: true}, true)
	if err != nil {
		t.Fatal(err)
	}
	var results []mcpweight.Result
	if err := json.Unmarshal([]byte(out), &results); err != nil {
		t.Fatalf("report is not JSON: %v\n%s", err, out)
	}
	if len(results) != 1 || !results[0].Measured || results[0].Tools != 1 || results[0].Cause != "" {
		t.Fatalf("results = %+v, want the one tool of the deep server measured", results)
	}
}

func TestMCPWeightTextReportRendersEachLineKind(t *testing.T) {
	results := []mcpweight.Result{
		{Name: "fast", Transport: agent.TransportStdio, Measured: true, Tools: 2, Bytes: 40, Tokens: 10},
		{Name: "slow", Transport: agent.TransportStdio, Cause: mcpweight.CauseTimeout, Detail: "no answer"},
		{Name: "remote", Transport: "http", Cause: mcpweight.CauseNotStdio},
		{Name: "stopper", Transport: agent.TransportStdio, Measured: true, Tools: 1, Cause: mcpweight.CauseStop, Detail: "EOF"},
		{Name: "waiting", Transport: agent.TransportStdio, Cause: mcpweight.CauseCanceled, Detail: "context canceled"},
		{Name: "dying", Transport: agent.TransportStdio, Cause: mcpweight.CauseExited, Stderr: "missing token"},
	}
	out := renderMCPWeight(clitext.NewMessages(), testLanguage()(), "text", results)
	wants := []string{
		"fast (stdio): 2 tools, 40 bytes, about 10 tokens (estimate)",
		"slow (stdio): not measured: the server did not answer in time\n",
		"remote (http): not measured: the transport is not stdio, so the server is not started",
		"stopper: measured, but the measure stopped: the server did not stop cleanly\n",
		"waiting (stdio): not measured: the measure was canceled before the server answered\n",
		"dying (stdio): not measured: the server exited before answering\nstderr: \"missing token\"",
	}
	for _, want := range wants {
		if !strings.Contains(out, want) {
			t.Errorf("text report misses %q:\n%s", want, out)
		}
	}
}

func TestMCPWeightTextReportNeverShowsTheGoErrorText(t *testing.T) {
	results := []mcpweight.Result{
		{Name: "late", Transport: agent.TransportStdio, Cause: mcpweight.CauseBudget, Detail: "the measure budget of all the servers is spent"},
		{Name: "stopper", Transport: agent.TransportStdio, Measured: true, Tools: 1, Cause: mcpweight.CauseStop, Detail: "close pipe: file already closed"},
	}
	out := renderMCPWeight(clitext.NewMessages(), testLanguage()(), "text", results)
	for _, leaked := range []string{"the measure budget of all the servers is spent", "file already closed", "stderr"} {
		if strings.Contains(out, leaked) {
			t.Errorf("text report shows %q, the Go error text must stay out of the rendering:\n%s", leaked, out)
		}
	}
}

func TestMCPWeightTextReportLocalizesABudgetCauseInFrench(t *testing.T) {
	results := []mcpweight.Result{{Name: "late", Transport: agent.TransportStdio, Cause: mcpweight.CauseBudget, Detail: "the measure budget of all the servers is spent"}}
	out := renderMCPWeight(clitext.NewMessages(), fixedLanguage(i18n.French)(), "text", results)
	want := "late (stdio) : non mesuré : le budget de mesure est épuisé avant la réponse du serveur"
	if !strings.Contains(out, want) {
		t.Fatalf("fr report misses %q:\n%s", want, out)
	}
	if strings.Contains(out, "budget of all") {
		t.Fatalf("fr report carries the English error text:\n%s", out)
	}
}

func TestMCPWeightCauseKeyMapsCanceledToItsOwnText(t *testing.T) {
	if got := mcpWeightCauseKey(mcpweight.CauseCanceled); got != clitext.ToolWeightCauseCanceled {
		t.Fatalf("mcpWeightCauseKey(canceled) = %q, want %q", got, clitext.ToolWeightCauseCanceled)
	}
}

func testKeeper(t *testing.T) *mcpregistry.Keeper {
	t.Helper()
	useVaultState(t)
	return mcpregistry.NewKeeper(vault.DefaultDir())
}

func mcpWeightOut(ctx context.Context, messages *clitext.Messages, lang i18n.Language, agents agentLookup, measurer *mcpweight.Measurer, store *state.State, keeper *mcpregistry.Keeper, req mcpWeightRequest, asJSON bool) (string, error) {
	res, err := mcpWeightReport(ctx, messages, lang, agents, measurer, store, keeper, req)
	if err != nil {
		return "", err
	}
	return cli.Render(messages, res, nil, asJSON, lang)
}
