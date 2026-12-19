package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestMCPWeightNamesDisabledAndUnusedServersWithTheirOwnCause(t *testing.T) {
	const command = "/nonexistent/herrscher-mcp-cmd-test"
	store := weightRegistry(t,
		state.MCPServer{Name: "used", Transport: transportStdio, Command: command, Status: state.MCPPending},
		state.MCPServer{Name: "idle", Transport: transportStdio, Command: command, Status: state.MCPPending},
		state.MCPServer{Name: "off", Transport: transportStdio, Command: command, Status: state.MCPDisabled},
	)
	useFor(t, store, "withheld", "used", "off")
	agents := singleAgent{name: "withheld", home: t.TempDir()}
	out, err := mcpWeightReport(context.Background(), clitext.NewMessages(), testLanguage()(), agents, mcpweight.NewMeasurer(), store, testKeeper(t), mcpWeightRequest{agent: "withheld", asJSON: true})
	if err != nil {
		t.Fatal(err)
	}
	var results []mcpweight.Result
	if err := json.Unmarshal([]byte(out), &results); err != nil {
		t.Fatalf("report is not JSON: %v\n%s", err, out)
	}
	causes := make(map[string]mcpweight.Cause, len(results))
	for _, result := range results {
		causes[result.Name] = result.Cause
	}
	want := map[string]mcpweight.Cause{"used": mcpweight.CauseNotStarted, "idle": mcpweight.CauseUnused, "off": mcpweight.CauseDisabled}
	if len(causes) != len(want) {
		t.Fatalf("causes = %v, want %v", causes, want)
	}
	for name, cause := range want {
		if causes[name] != cause {
			t.Errorf("%s cause = %q, want %q", name, causes[name], cause)
		}
	}
}

func TestMCPWeightTextTellsDisabledFromUnused(t *testing.T) {
	results := []mcpweight.Result{
		{Name: "off", Transport: agent.TransportStdio, Cause: mcpweight.CauseDisabled},
		{Name: "idle", Transport: agent.TransportStdio, Cause: mcpweight.CauseUnused},
	}
	out := renderMCPWeight(clitext.NewMessages(), testLanguage()(), "text", results)
	wants := []string{
		"off (stdio): not loaded: the server is disabled\n",
		"idle (stdio): not loaded: this agent does not use the server\n",
	}
	for _, want := range wants {
		if !strings.Contains(out, want) {
			t.Errorf("text report misses %q:\n%s", want, out)
		}
	}
}

func TestMCPImportOfATrackedFileIsATypedNotice(t *testing.T) {
	path := trackedImportFile(t, importedDocument)
	cmds, _ := mcpTestRegistry(t, fakeProbe("", true))
	_, err := runMCP(t, cmds, verbMCPImport, map[string]string{paramMCPFrom: path})
	noticed, ok := errors.AsType[contracts.NoticeError](err)
	if !ok {
		t.Fatalf("err = %v carries no typed notice", err)
	}
	notice := noticed.Notice()
	if notice.Code != contracts.CodeMCPImportTracked {
		t.Fatalf("notice code = %v, want CodeMCPImportTracked", notice.Code)
	}
	if len(notice.Args) != 1 || fmt.Sprint(notice.Args[0].Value()) != path {
		t.Fatalf("notice args = %v, want the file %s", describeNoticeArgs(notice.Args), path)
	}
}

func TestMCPListEntriesExposeTheDefaultUseOfEachServer(t *testing.T) {
	store := weightRegistry(t,
		state.MCPServer{Name: "shared", Transport: transportStdio, Command: "/nonexistent/herrscher-mcp-cmd-test", Status: state.MCPPending},
		state.MCPServer{Name: "private", Transport: transportStdio, Command: "/nonexistent/herrscher-mcp-cmd-test", Status: state.MCPPending},
	)
	if err := store.SetMCPDefaultUse("shared", true); err != nil {
		t.Fatal(err)
	}
	entries := mcpRegistry{store: store}.listEntries()
	got := make(map[string]bool, len(entries))
	for _, entry := range entries {
		got[entry.Name] = entry.DefaultUse
	}
	if !got["shared"] || got["private"] {
		t.Fatalf("default use = %v, want shared true and private false", got)
	}
	body, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"name":"shared"`) || !strings.Contains(string(body), `"default_use":true`) {
		t.Fatalf("list JSON = %s, want the server with default_use true", body)
	}
}
