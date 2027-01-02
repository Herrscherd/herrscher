package mcpcmd_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcmd"
)

type providerRecord struct {
	Provider string `json:"provider"`
	Name     string `json:"name"`
	File     string `json:"file"`
	Section  string `json:"section"`
	Scope    string `json:"scope"`
	Tracked  bool   `json:"tracked"`
	State    string `json:"state"`
}

const (
	writingKind   = "fake"
	writingFile   = ".fake/mcp.json"
	writingSecond = "other"
)

func engineWriting(kind string) declaration.MCPEngine {
	return declaration.MCPEngine{Kind: kind, DisplayName: "Fake " + kind, Files: backend.MCPFilesDeclaration{Worktree: writingFile, Section: "mcpServers"}}
}

func sessionLook(kind string, state mcpcmd.ProviderState, tracked bool) mcpcmd.ProviderLook {
	return mcpcmd.ProviderLook{Kind: kind, Tracked: tracked, State: state}
}

func looksOf(looks ...mcpcmd.ProviderLook) func(context.Context, func(string) (string, bool)) []mcpcmd.ProviderLook {
	return func(context.Context, func(string) (string, bool)) []mcpcmd.ProviderLook { return looks }
}

func providersJSON(t *testing.T, d *desk) []providerRecord {
	t.Helper()
	out, err := d.runJSON(t, "providers", args{})
	if err != nil {
		t.Fatal(err)
	}
	var rows []providerRecord
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("providers --json is not a list of rows: %v\n%s", err, out)
	}
	return rows
}

func TestMCPProvidersListsEachEngineThatDeclaresAWorktreeFileSortedByProvider(t *testing.T) {
	engines := []declaration.MCPEngine{engineWriting(writingSecond), engineWriting(writingKind), {Kind: "bare", DisplayName: "Bare"}}
	desk := newDesk(t, setup{engines: engines})
	rows := providersJSON(t, desk)
	want := []providerRecord{
		{Provider: writingKind, Name: "Fake fake", File: writingFile, Section: "mcpServers", Scope: "worktree", State: "current"},
		{Provider: writingSecond, Name: "Fake other", File: writingFile, Section: "mcpServers", Scope: "worktree", State: "current"},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows = %+v, want %+v", rows, want)
	}
	for idx := range want {
		if rows[idx] != want[idx] {
			t.Fatalf("row %d = %+v, want %+v", idx, rows[idx], want[idx])
		}
	}
}

func TestMCPProvidersStateIsTheWorstOfTheSessionsOfItsEngine(t *testing.T) {
	cases := []struct {
		name  string
		looks []mcpcmd.ProviderLook
		want  string
	}{
		{"no session", nil, "current"},
		{"current", []mcpcmd.ProviderLook{sessionLook(writingKind, mcpcmd.ProviderCurrent, false)}, "current"},
		{"stale before current", []mcpcmd.ProviderLook{sessionLook(writingKind, mcpcmd.ProviderStale, false), sessionLook(writingKind, mcpcmd.ProviderCurrent, false)}, "stale"},
		{"stale beats current", []mcpcmd.ProviderLook{sessionLook(writingKind, mcpcmd.ProviderCurrent, false), sessionLook(writingKind, mcpcmd.ProviderStale, false)}, "stale"},
		{"consent beats stale", []mcpcmd.ProviderLook{sessionLook(writingKind, mcpcmd.ProviderStale, false), sessionLook(writingKind, mcpcmd.ProviderConsent, false)}, "consent"},
		{"failed beats consent", []mcpcmd.ProviderLook{sessionLook(writingKind, mcpcmd.ProviderConsent, false), sessionLook(writingKind, mcpcmd.ProviderFailed, false)}, "failed"},
		{"another engine is not counted", []mcpcmd.ProviderLook{sessionLook(writingSecond, mcpcmd.ProviderFailed, false)}, "current"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			desk := newDesk(t, setup{engines: []declaration.MCPEngine{engineWriting(writingKind), engineWriting(writingSecond)}, providers: looksOf(tc.looks...)})
			for _, row := range providersJSON(t, desk) {
				if row.Provider == writingKind && row.State != tc.want {
					t.Fatalf("state = %q, want %q", row.State, tc.want)
				}
			}
		})
	}
}

func TestMCPProvidersTracksAnEngineWhenAnySessionTracksItsFile(t *testing.T) {
	cases := []struct {
		name    string
		looks   []mcpcmd.ProviderLook
		tracked bool
	}{
		{"no session", nil, false},
		{"untracked", []mcpcmd.ProviderLook{sessionLook(writingKind, mcpcmd.ProviderCurrent, false)}, false},
		{"tracked by one of two", []mcpcmd.ProviderLook{sessionLook(writingKind, mcpcmd.ProviderCurrent, false), sessionLook(writingKind, mcpcmd.ProviderStale, true)}, true},
		{"tracked before untracked", []mcpcmd.ProviderLook{sessionLook(writingKind, mcpcmd.ProviderCurrent, true), sessionLook(writingKind, mcpcmd.ProviderStale, false)}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			desk := newDesk(t, setup{engines: []declaration.MCPEngine{engineWriting(writingKind)}, providers: looksOf(tc.looks...)})
			rows := providersJSON(t, desk)
			if len(rows) != 1 || rows[0].Tracked != tc.tracked {
				t.Fatalf("rows = %+v, want tracked %v", rows, tc.tracked)
			}
		})
	}
}

func TestMCPProvidersAnswersWithoutAnyLookWhenNoSessionIsKnown(t *testing.T) {
	desk := newDesk(t, setup{engines: []declaration.MCPEngine{engineWriting(writingKind)}})
	rows := providersJSON(t, desk)
	if len(rows) != 1 || rows[0].State != "current" || rows[0].Tracked {
		t.Fatalf("rows = %+v, want one current untracked provider", rows)
	}
}

func TestMCPProvidersNamesTheStateAndTrackingInText(t *testing.T) {
	desk := newDesk(t, setup{engines: []declaration.MCPEngine{engineWriting(writingKind)}, providers: looksOf(sessionLook(writingKind, mcpcmd.ProviderStale, true))})
	out, err := desk.run(t, "providers", args{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Fake fake") || !strings.Contains(out, writingFile) || !strings.Contains(out, "stale") || !strings.Contains(out, "tracked by git") {
		t.Fatalf("text = %q, want the name, the file, the state and the tracking", out)
	}
}
