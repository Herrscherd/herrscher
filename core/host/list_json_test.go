package host

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestScheduleListJSONCarriesEachDefinition(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	reg := testScheduleRegistry(t, st, nil)
	if err := st.PutSchedule(schedule.Schedule{
		Name: "digest", Session: "live", Every: "24h", Task: "summarise",
		CreatedAt: time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("PutSchedule: %v", err)
	}
	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"schedule", "list", "--json"}))
	if err != nil {
		t.Fatalf("schedule list --json: %v", err)
	}
	var got []schedule.Schedule
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("unmarshal %q: %v", out, err)
	}
	if len(got) != 1 || got[0].Name != "digest" || got[0].Session != "live" || got[0].Every != "24h" || got[0].Task != "summarise" {
		t.Fatalf("schedule list --json = %+v", got)
	}
}

func TestScheduleListJSONIsAnEmptyArrayWhenThereIsNothing(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	reg := testScheduleRegistry(t, st, nil)
	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"schedule", "list", "--json"}))
	if err != nil {
		t.Fatalf("schedule list --json: %v", err)
	}
	if out != "[]" {
		t.Fatalf("schedule list --json = %q, want []", out)
	}
}

func TestMCPListJSONCarriesEachServer(t *testing.T) {
	cmds, _ := mcpTestRegistry(t, fakeProbe("", false))
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp", paramMCPArgs: `["--root","/srv"]`}); err != nil {
		t.Fatal(err)
	}
	res, err := cmds[verbMCPList].Run(context.Background(), contracts.Input{JSON: true})
	if err != nil {
		t.Fatalf("mcp list --json: %v", err)
	}
	text, ok := res.Data().(string)
	if !ok {
		t.Fatal("mcp list --json returned no text")
	}
	var got []state.MCPServer
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("unmarshal %q: %v", text, err)
	}
	if len(got) != 1 || got[0].Name != "docs" || got[0].Command != "docs-mcp" || len(got[0].Args) != 2 {
		t.Fatalf("mcp list --json = %+v", got)
	}
}

func TestSkillListJSONCarriesLearnedAndInstalledSkills(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	installed := filepath.Join(home, filepath.FromSlash(declaration.SkillsDirs()[0]), "ship")
	if err := os.MkdirAll(installed, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: ship\ndescription: Ship the branch\n---\nbody\n"
	if err := os.WriteFile(filepath.Join(installed, "SKILL.md"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	mem := &fakeMemory{nodes: map[string]contracts.Node{
		"deploy": {Key: "deploy", Kind: contracts.KindSkill, Meta: map[string]string{contracts.MetaApproved: "yes", contracts.MetaLastSeen: "2026-12-01"}},
	}}
	res, err := listSkillsJSON(context.Background(), mem, contracts.Input{JSON: true})
	if err != nil {
		t.Fatalf("skill list --json: %v", err)
	}
	text, ok := res.Data().(string)
	if !ok {
		t.Fatal("skill list --json returned no text")
	}
	var got []skillRow
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("unmarshal %q: %v", text, err)
	}
	byName := make(map[string]skillRow)
	for _, row := range got {
		byName[row.Origin+"/"+row.Name] = row
	}
	learned, okLearned := byName[skillOriginLearned+"/deploy"]
	if !okLearned || !learned.Approved || learned.LastSeen != "2026-12-01" {
		t.Fatalf("learned skill = %+v in %+v", learned, got)
	}
	shipped, okInstalled := byName[skillOriginInstalled+"/ship"]
	if !okInstalled || shipped.Description != "Ship the branch" || shipped.Path != installed {
		t.Fatalf("installed skill = %+v in %+v", shipped, got)
	}
}

func skillRowsFor(t *testing.T, nodes ...contracts.Node) []skillRow {
	t.Helper()
	mem := &fakeMemory{nodes: make(map[string]contracts.Node, len(nodes))}
	for _, n := range nodes {
		mem.nodes[n.Key] = n
	}
	res, err := listSkillsJSON(context.Background(), mem, contracts.Input{JSON: true})
	if err != nil {
		t.Fatalf("skill list --json: %v", err)
	}
	text, ok := res.Data().(string)
	if !ok {
		t.Fatal("skill list --json returned no text")
	}
	var rows []skillRow
	if err := json.Unmarshal([]byte(text), &rows); err != nil {
		t.Fatalf("unmarshal %q: %v", text, err)
	}
	return rows
}

func learnedSkillNode(key, description string, meta map[string]string) contracts.Node {
	return contracts.Node{Key: key, Kind: contracts.KindSkill, Title: description, Meta: meta}
}

func TestSkillListJSONNamesALearnedSkillByItsTail(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rows := skillRowsFor(t, learnedSkillNode("agents/alpha/skills/deploy", "Deploy the branch", nil))
	if len(rows) != 1 || rows[0].Name != "deploy" || rows[0].Description != "Deploy the branch" {
		t.Fatalf("learned skill rows = %+v, want the short name and the menu description", rows)
	}
}

func TestSkillListJSONSharingFollowsTheApproval(t *testing.T) {
	cases := []struct {
		name string
		meta map[string]string
		want string
	}{
		{"approved", map[string]string{contracts.MetaApproved: "true"}, "approved"},
		{"private", nil, "private"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			rows := skillRowsFor(t, learnedSkillNode("agents/alpha/skills/deploy", "Deploy", tc.meta))
			if len(rows) != 1 || rows[0].Sharing != tc.want {
				t.Fatalf("rows = %+v, want sharing %q", rows, tc.want)
			}
		})
	}
}

func TestSkillListJSONCountsEachSkillMenuTokens(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rows := skillRowsFor(t, learnedSkillNode("agents/alpha/skills/deploy", "Deploy the branch", nil))
	want := contextwindow.EstimateBytes(len("- deploy: Deploy the branch\n"))
	if len(rows) != 1 || rows[0].MenuTokens != want {
		t.Fatalf("rows = %+v, want menuTokens %d", rows, want)
	}
}

func TestSkillListJSONCarriesTheInstalledVersionAndMenuTokens(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	installed := filepath.Join(home, filepath.FromSlash(declaration.SkillsDirs()[0]), "rust-book")
	if err := os.MkdirAll(installed, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: rust-book\ndescription: Rust\nversion: 14\n---\nbody\n"
	if err := os.WriteFile(filepath.Join(installed, "SKILL.md"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	rows := skillRowsFor(t)
	if len(rows) != 1 || rows[0].Version != "14" || rows[0].MenuTokens != contextwindow.EstimateBytes(len("- rust-book: Rust\n")) {
		t.Fatalf("installed rows = %+v, want version 14 and its menu tokens", rows)
	}
}

func TestSkillListJSONScopesAPrivateLearnedSkillToItsAgent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rows := skillRowsFor(t, learnedSkillNode("agents/alpha/skills/deploy", "Deploy", nil))
	if len(rows) != 1 || rows[0].Scope != skillScopeAgent || len(rows[0].Agents) != 1 || rows[0].Agents[0] != "alpha" {
		t.Fatalf("rows = %+v, want scope agent owned by alpha", rows)
	}
}

func TestSkillListJSONScopesAnApprovedLearnedSkillToTheProject(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	meta := map[string]string{contracts.MetaApproved: "true"}
	rows := skillRowsFor(t, learnedSkillNode("agents/alpha/skills/deploy", "Deploy", meta))
	if len(rows) != 1 || rows[0].Scope != skillScopeProject || len(rows[0].Agents) != 0 {
		t.Fatalf("rows = %+v, want scope project with no owner", rows)
	}
}

func TestSkillListJSONScopesAnInstalledSkillToTheUser(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	installed := filepath.Join(home, filepath.FromSlash(declaration.SkillsDirs()[0]), "ship")
	if err := os.MkdirAll(installed, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(installed, "SKILL.md"), []byte("---\nname: ship\ndescription: Ship\n---\nbody\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rows := skillRowsFor(t)
	if len(rows) != 1 || rows[0].Scope != skillScopeUser || len(rows[0].Agents) != 0 {
		t.Fatalf("rows = %+v, want scope user with no owner", rows)
	}
}

func TestSkillListJSONNamesNoOwnerOutsideTheAgentLayout(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rows := skillRowsFor(t, learnedSkillNode("notes/alpha/skills/deploy", "Deploy", nil))
	if len(rows) != 1 || len(rows[0].Agents) != 0 {
		t.Fatalf("rows = %+v, want no owner for a key outside agents/<name>/skills", rows)
	}
}
