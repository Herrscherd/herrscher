package mcpcmd_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
)

const absentCommand = "/nonexistent/herrscher-mcp-cmd-test"

func stdioServer(name string) mcp.Record {
	return mcp.Record{Name: name, Transport: mcp.TransportStdio, Command: absentCommand, Status: mcp.StatusPending}
}

func deskOf(t *testing.T, given setup, records ...mcp.Record) *desk {
	t.Helper()
	opened := newDesk(t, given)
	if err := opened.store.AddMCPServers(records); err != nil {
		t.Fatal(err)
	}
	return opened
}

func (d *desk) used(t *testing.T, servers ...string) *desk {
	t.Helper()
	for _, server := range servers {
		if err := d.store.SetMCPAgentUse(knownAgent, server, true); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func (d *desk) weigh(t *testing.T, given args) []mcpweight.Result {
	t.Helper()
	out, err := d.runJSON(t, "weight", given)
	if err != nil {
		t.Fatal(err)
	}
	var results []mcpweight.Result
	if err := json.Unmarshal([]byte(out), &results); err != nil {
		t.Fatalf("report is not JSON: %v\n%s", err, out)
	}
	return results
}

func causesOf(results []mcpweight.Result) map[string]mcpweight.Cause {
	causes := make(map[string]mcpweight.Cause, len(results))
	for index := range results {
		causes[results[index].Name] = results[index].Cause
	}
	return causes
}

func requireLines(t *testing.T, report string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(report, want) {
			t.Errorf("report misses %q:\n%s", want, report)
		}
	}
}

func weightReport(t *testing.T, given setup) string {
	t.Helper()
	report, err := newDesk(t, given).run(t, "weight", args{"agent": knownAgent, "deep": "true"})
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func TestMCPWeightRefusesAnUnknownAgent(t *testing.T) {
	if _, err := newDesk(t, setup{}).run(t, "weight", args{"agent": "ghost"}); !errors.Is(err, errUnknownAgent) {
		t.Fatalf("weight of an unknown agent = %v, want the refusal of the agents", err)
	}
}

func TestMCPWeightWithoutServersReportsAnEmptyList(t *testing.T) {
	out, err := newDesk(t, setup{}).runJSON(t, "weight", args{"agent": knownAgent})
	if err != nil {
		t.Fatal(err)
	}
	if out != "[]" {
		t.Fatalf("report = %q, want an empty JSON list", out)
	}
}

func TestMCPWeightWithoutDeepSaysWhyNoServerIsMeasured(t *testing.T) {
	off := stdioServer("off")
	off.Status = mcp.StatusDisabled
	remote := mcp.Record{Name: "remote", Transport: mcp.TransportHTTP, URL: "https://example.invalid/mcp", Status: mcp.StatusPending}
	desk := deskOf(t, setup{}, stdioServer("local"), remote, stdioServer("idle"), off).used(t, "local", "remote", "off")

	causes := causesOf(desk.weigh(t, args{"agent": knownAgent}))
	want := map[string]mcpweight.Cause{
		"local":  mcpweight.CauseNotStarted,
		"remote": mcpweight.CauseNotStdio,
		"idle":   mcpweight.CauseUnused,
		"off":    mcpweight.CauseDisabled,
	}
	if len(causes) != len(want) {
		t.Fatalf("causes = %v, want %v", causes, want)
	}
	for name, cause := range want {
		if causes[name] != cause {
			t.Errorf("%s cause = %q, want %q", name, causes[name], cause)
		}
	}
	if len(desk.measurer.measured) != 0 {
		t.Fatalf("started %v, want no server started without --deep", desk.measurer.measured)
	}
}

func TestMCPWeightDeepMeasuresTheServerWithItsSecretsAndMasksThem(t *testing.T) {
	desk := newDesk(t, setup{results: []mcpweight.Result{{Name: "docs", Transport: mcp.TransportStdio, Cause: mcpweight.CauseExited, Stderr: "refused " + knownSecret}}})
	desk.addDocsWith(t, knownSecret)

	results := desk.used(t, "docs").weigh(t, args{"agent": knownAgent, "deep": "true"})
	if len(desk.measurer.measured) != 1 || desk.measurer.measured[0].Env["TOKEN"] != knownSecret {
		t.Fatalf("measured = %v, want docs started with the value the vault holds", desk.measurer.measured)
	}
	if len(results) != 1 || results[0].Stderr != "refused "+masked {
		t.Fatalf("results = %+v, want the value masked in what the server wrote", results)
	}
}

func TestMCPWeightOfARoleWeighsOnlyTheServersItKeeps(t *testing.T) {
	kept := &mcpregistry.Selection{Role: "worker", Applied: true, Servers: []string{"keep"}, Kept: []string{"keep"}, Dropped: []string{"drop"}}
	desk := deskOf(t, setup{selection: kept}, stdioServer("keep"), stdioServer("drop")).used(t, "keep", "drop")
	if results := desk.weigh(t, args{"agent": knownAgent, "role": "worker"}); len(results) != 1 || results[0].Name != "keep" {
		t.Fatalf("results = %+v, want only the kept server", results)
	}
	desk.weigh(t, args{"agent": knownAgent, "role": "worker", "deep": "true"})
	if len(desk.measurer.measured) != 1 || desk.measurer.measured[0].Name != "keep" {
		t.Fatalf("measured = %v, want only the kept server started", desk.measurer.measured)
	}
}

func TestMCPWeightSaysWhatTheRoleKeeps(t *testing.T) {
	cases := []struct {
		name      string
		selection *mcpregistry.Selection
		want      string
	}{
		{name: "profile", selection: &mcpregistry.Selection{Role: "worker", Applied: true, Kept: []string{"keep"}, Dropped: []string{"drop"}}, want: "Profile of role worker: loaded keep, left out drop."},
		{name: "no profile", selection: &mcpregistry.Selection{Role: "worker"}, want: "No profile for role worker: every server is loaded."},
		{name: "no role", selection: &mcpregistry.Selection{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := weightReport(t, setup{selection: tc.selection})
			if tc.want == "" && (strings.Contains(report, "Profile of role") || strings.Contains(report, "No profile for role")) {
				t.Fatalf("a report without role must not talk about profiles:\n%s", report)
			}
			requireLines(t, report, tc.want)
		})
	}
}

func TestMCPWeightReportRendersEachLineKindWithoutTheGoErrorText(t *testing.T) {
	report := weightReport(t, setup{results: []mcpweight.Result{
		{Name: "fast", Transport: mcp.TransportStdio, Measured: true, Tools: 2, Bytes: 40, Tokens: 10},
		{Name: "slow", Transport: mcp.TransportStdio, Cause: mcpweight.CauseTimeout, Detail: "no answer"},
		{Name: "remote", Transport: mcp.TransportHTTP, Cause: mcpweight.CauseNotStdio},
		{Name: "stopper", Transport: mcp.TransportStdio, Measured: true, Tools: 1, Cause: mcpweight.CauseStop, Detail: "close pipe: file already closed"},
		{Name: "waiting", Transport: mcp.TransportStdio, Cause: mcpweight.CauseCanceled, Detail: "context canceled"},
		{Name: "dying", Transport: mcp.TransportStdio, Cause: mcpweight.CauseExited, Stderr: "missing token"},
		{Name: "off", Transport: mcp.TransportStdio, Cause: mcpweight.CauseDisabled},
		{Name: "idle", Transport: mcp.TransportStdio, Cause: mcpweight.CauseUnused},
	}})
	requireLines(
		t, report,
		"fast (stdio): 2 tools, 40 bytes, about 10 tokens (estimate)",
		"slow (stdio): not measured: the server did not answer in time\n",
		"remote (http): not measured: the transport is not stdio, so the server is not started",
		"stopper: measured, but the measure stopped: the server did not stop cleanly\n",
		"waiting (stdio): not measured: the measure was canceled before the server answered\n",
		"dying (stdio): not measured: the server exited before answering\nstderr: \"missing token\"",
		"off (stdio): not loaded: the server is disabled\n",
		"idle (stdio): not loaded: this agent does not use the server\n",
	)
	for _, leaked := range []string{"no answer", "file already closed", "context canceled"} {
		if strings.Contains(report, leaked) {
			t.Errorf("report shows the Go error text %q:\n%s", leaked, report)
		}
	}
}

func TestMCPWeightReportSpeaksTheLanguageOfTheOperator(t *testing.T) {
	report := weightReport(t, setup{lang: i18n.French, results: []mcpweight.Result{{Name: "late", Transport: mcp.TransportStdio, Cause: mcpweight.CauseBudget}}})
	requireLines(t, report, "late (stdio) : non mesuré : le budget de mesure est épuisé avant la réponse du serveur")
}
