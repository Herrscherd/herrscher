package host

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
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
	out, err := dispatchText(context.Background(), reg, []string{"schedule", "list", "--json"})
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
	out, err := dispatchText(context.Background(), reg, []string{"schedule", "list", "--json"})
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
	text, err := renderResult(res, true)
	if err != nil {
		t.Fatalf("mcp list --json render: %v", err)
	}
	var got []mcp.Record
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
	res, err := listSkillsJSON(context.Background(), mem, &config.Config{}, contracts.Input{JSON: true})
	if err != nil {
		t.Fatalf("skill list --json: %v", err)
	}
	text, renderErr := renderJSONResult(res)
	if renderErr != nil {
		t.Fatal(renderErr)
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
	return skillRowsWithConfig(t, config.Config{}, nodes...)
}

func skillRowsWithConfig(t *testing.T, cfg config.Config, nodes ...contracts.Node) []skillRow {
	t.Helper()
	mem := &fakeMemory{nodes: make(map[string]contracts.Node, len(nodes))}
	for _, n := range nodes {
		mem.nodes[n.Key] = n
	}
	res, err := listSkillsJSON(context.Background(), mem, &cfg, contracts.Input{JSON: true})
	if err != nil {
		t.Fatalf("skill list --json: %v", err)
	}
	text, renderErr := renderJSONResult(res)
	if renderErr != nil {
		t.Fatal(renderErr)
	}
	var rows []skillRow
	if err := json.Unmarshal([]byte(text), &rows); err != nil {
		t.Fatalf("unmarshal %q: %v", text, err)
	}
	return rows
}

func learnedSkillNode(key, description string, meta map[string]string) contracts.Node {
	return contracts.Node{Key: key, Kind: contracts.KindSkill, Title: description, Body: "corps", Meta: meta}
}

func writeInstalledSkill(t *testing.T, home, name, body string) {
	t.Helper()
	dir := filepath.Join(home, filepath.FromSlash(declaration.SkillsDirs()[0]), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSkillListJSONNamesALearnedSkillByItsKeyAndLabelsItByItsTail(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rows := skillRowsFor(t, learnedSkillNode("agents/alpha/skills/deploy", "Deploy the branch", nil))
	if len(rows) != 1 || rows[0].Name != "agents/alpha/skills/deploy" || rows[0].Label != "deploy" || rows[0].Description != "Deploy the branch" {
		t.Fatalf("learned skill rows = %+v, want the key as name, the tail as label and the menu description", rows)
	}
}

func TestSkillListJSONGivesEachSkillOfTheSameTailADistinctName(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeInstalledSkill(t, home, "deploy", "---\nname: deploy\ndescription: Installed\n---\nbody\n")
	rows := skillRowsFor(
		t,
		learnedSkillNode("agents/alpha/skills/deploy", "Alpha", nil),
		learnedSkillNode("agents/beta/skills/deploy", "Beta", nil),
	)
	names := make(map[string]string)
	for _, row := range rows {
		if row.Label != "deploy" {
			t.Fatalf("row %+v, want label deploy", row)
		}
		if _, dup := names[row.Name]; dup {
			t.Fatalf("name %q is listed twice in %+v", row.Name, rows)
		}
		names[row.Name] = row.Origin
	}
	want := map[string]string{
		"agents/alpha/skills/deploy": skillOriginLearned,
		"agents/beta/skills/deploy":  skillOriginLearned,
		"deploy":                     skillOriginInstalled,
	}
	if len(names) != len(want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	for name, origin := range want {
		if names[name] != origin {
			t.Fatalf("names = %v, want %q from %q", names, name, origin)
		}
	}
}

func TestSkillListJSONKeepsTheKeyAndTheTailOfAnApprovedSkill(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	meta := map[string]string{contracts.MetaApproved: "true"}
	rows := skillRowsFor(t, learnedSkillNode("agents/alpha/skills/deploy", "Deploy", meta))
	if len(rows) != 1 || rows[0].Name != "agents/alpha/skills/deploy" || rows[0].Label != "deploy" || rows[0].Scope != skillScopeProject {
		t.Fatalf("approved rows = %+v, want the key as name, deploy as label and scope project", rows)
	}
}

func TestSkillListJSONNamesNoOwnerOutsideTheSkillsDirectory(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rows := skillRowsFor(t, learnedSkillNode("agents/alpha/notes/deploy", "Deploy", nil))
	if len(rows) != 1 || len(rows[0].Agents) != 0 || rows[0].Scope != skillScopeAgent {
		t.Fatalf("rows = %+v, want scope agent with no owner for a key outside agents/<name>/skills", rows)
	}
}

func TestSkillListJSONNormalizesTheMenuDescriptionAsTheEngineWritesIt(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rows := skillRowsFor(t, learnedSkillNode("agents/alpha/skills/deploy", "  Deploy   the branch ", nil))
	want := contextwindow.EstimateBytes(len("- deploy: Deploy the branch\n"))
	if len(rows) != 1 || rows[0].Description != "Deploy the branch" || rows[0].MenuTokens != want {
		t.Fatalf("rows = %+v, want description %q and menuTokens %d", rows, "Deploy the branch", want)
	}
}

func TestSkillListJSONListsTheConfiguredRootsAsUserSkills(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := t.TempDir()
	dir := filepath.Join(root, "ship")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: ship\ndescription: Ship\n---\nbody\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Skills: &config.SkillsConfig{Roots: []string{root}}}
	rows := skillRowsWithConfig(t, cfg)
	if len(rows) != 1 || rows[0].Origin != skillOriginConfig || rows[0].Scope != skillScopeUser || rows[0].Name != dir || rows[0].Label != "ship" || rows[0].Path != dir || !rows[0].Offered {
		t.Fatalf("configured rows = %+v, want the config origin, scope user and the directory as name", rows)
	}
}

func TestSkillListJSONOffersNothingWhenSkillsAreSwitchedOff(t *testing.T) {
	off := false
	on := true
	cases := []struct {
		name string
		cfg  config.Config
		want bool
	}{
		{"unset", config.Config{}, true},
		{"on", config.Config{Skills: &config.SkillsConfig{Enabled: &on}}, true},
		{"off", config.Config{Skills: &config.SkillsConfig{Enabled: &off}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			rows := skillRowsWithConfig(t, tc.cfg, learnedSkillNode("agents/alpha/skills/deploy", "Deploy", nil))
			if len(rows) != 1 || rows[0].Offered != tc.want {
				t.Fatalf("rows = %+v, want offered %v", rows, tc.want)
			}
		})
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

func TestSkillListJSONOffersEachAgentsOwnDeployAndTheInstalledOneBehindThem(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeInstalledSkill(t, home, "deploy", "---\nname: deploy\ndescription: Installed\n---\nbody\n")
	rows := skillRowsFor(
		t,
		learnedSkillNode("agents/alpha/skills/deploy", "Alpha", nil),
		learnedSkillNode("agents/beta/skills/deploy", "Beta", nil),
	)
	offered := make(map[string]bool, len(rows))
	for _, row := range rows {
		offered[row.Origin+"/"+row.Name] = row.Offered
	}
	want := map[string]bool{
		skillOriginLearned + "/agents/alpha/skills/deploy": true,
		skillOriginLearned + "/agents/beta/skills/deploy":  true,
		skillOriginInstalled + "/deploy":                   true,
	}
	if len(offered) != len(want) {
		t.Fatalf("rows = %+v, want %d rows", rows, len(want))
	}
	for key, value := range want {
		if offered[key] != value {
			t.Fatalf("offered[%q] = %v, want %v in %+v", key, offered[key], value, rows)
		}
	}
}

func TestSkillListJSONOffersNoConfiguredSkillMaskedByAnInstalledOne(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeInstalledSkill(t, home, "ship", "---\nname: ship\ndescription: Installed\n---\nbody\n")
	root := t.TempDir()
	dir := filepath.Join(root, "ship")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: ship\ndescription: Configured\n---\nbody\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rows := skillRowsWithConfig(t, config.Config{Skills: &config.SkillsConfig{Roots: []string{root}}})
	if len(rows) != 2 {
		t.Fatalf("rows = %+v, want the installed and the configured ship", rows)
	}
	for _, row := range rows {
		if row.Origin == skillOriginInstalled && !row.Offered {
			t.Fatalf("installed ship is not offered in %+v", rows)
		}
		if row.Origin == skillOriginConfig && row.Offered {
			t.Fatalf("configured ship is offered although the installed one wins in %+v", rows)
		}
	}
}

func TestSkillListJSONListsWithoutOfferingWhenConfigIsUnreadable(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	writeInstalledSkill(t, home, "ship", "---\nname: ship\ndescription: Ship\n---\nbody\n")
	configPath := config.DefaultPath()
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	mem := &fakeMemory{nodes: map[string]contracts.Node{
		"agents/alpha/skills/deploy": learnedSkillNode("agents/alpha/skills/deploy", "Deploy", nil),
	}}
	res, err := listSkillsJSONFromDisk(context.Background(), mem, contracts.Input{JSON: true})
	if err != nil {
		t.Fatalf("skill list --json with an unreadable config failed: %v", err)
	}
	text, renderErr := renderJSONResult(res)
	if renderErr != nil {
		t.Fatal(renderErr)
	}
	var rows []skillRow
	if err := json.Unmarshal([]byte(text), &rows); err != nil {
		t.Fatalf("unmarshal %q: %v", text, err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v, want the learned and the installed skill", rows)
	}
	for _, row := range rows {
		if row.Offered {
			t.Fatalf("row %+v is offered while the config is unreadable", row)
		}
	}
}

func TestSkillListJSONOffersNoArchivedNorEmptyLearnedSkill(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeInstalledSkill(t, home, "deploy", "---\nname: deploy\ndescription: Installed\n---\nbody\n")
	archived := learnedSkillNode("agents/alpha/skills/ship", "Archived", map[string]string{contracts.MetaState: contracts.StateArchived})
	empty := learnedSkillNode("agents/alpha/skills/deploy", "Empty", nil)
	empty.Body = " \n"
	shared := learnedSkillNode("projects/p/skills/deploy", "Shared", nil)
	rows := skillRowsFor(t, archived, empty, shared)
	offered := make(map[string]bool, len(rows))
	for _, row := range rows {
		offered[row.Origin+"/"+row.Name] = row.Offered
	}
	want := map[string]bool{
		skillOriginLearned + "/agents/alpha/skills/ship":   false,
		skillOriginLearned + "/agents/alpha/skills/deploy": false,
		skillOriginLearned + "/projects/p/skills/deploy":   true,
		skillOriginInstalled + "/deploy":                   false,
	}
	if len(offered) != len(want) {
		t.Fatalf("rows = %+v, want %d rows", rows, len(want))
	}
	for key, value := range want {
		if offered[key] != value {
			t.Fatalf("offered[%q] = %v, want %v in %+v", key, offered[key], value, rows)
		}
	}
}

func TestSkillListJSONOffersTheSharedTwinOfAnEmptyPrivateSkill(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	empty := learnedSkillNode("agents/alpha/skills/deploy", "Private", nil)
	empty.Body = " \n"
	rows := skillRowsFor(
		t,
		learnedSkillNode("agents/alpha/skills/ship", "Ship", nil),
		empty,
		learnedSkillNode("projects/p/skills/deploy", "Shared", nil),
	)
	offered := make(map[string]bool, len(rows))
	for _, row := range rows {
		offered[row.Origin+"/"+row.Name] = row.Offered
	}
	if !offered[skillOriginLearned+"/projects/p/skills/deploy"] {
		t.Fatalf("the shared deploy is not offered in place of the empty private one: %+v", rows)
	}
	if offered[skillOriginLearned+"/agents/alpha/skills/deploy"] {
		t.Fatalf("the empty private deploy is offered: %+v", rows)
	}
}

func TestSkillListJSONOffersOneSharedSkillPerLabel(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rows := skillRowsFor(
		t,
		learnedSkillNode("projects/p/skills/deploy", "Shared p", nil),
		learnedSkillNode("projects/q/skills/deploy", "Shared q", nil),
	)
	var offered []string
	for _, row := range rows {
		if row.Label == "deploy" && row.Offered {
			offered = append(offered, row.Name)
		}
	}
	if len(offered) != 1 || offered[0] != "projects/p/skills/deploy" {
		t.Fatalf("offered deploy rows = %v, want the first shared one alone: %+v", offered, rows)
	}
}

func TestSkillListJSONRanksOverTheWholeListNotOnePage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeInstalledSkill(t, home, "ship", "---\nname: ship\ndescription: Installed\n---\nbody\n")
	nodes := []contracts.Node{learnedSkillNode("projects/p/skills/ship", "Shared", nil)}
	for idx := range 50 {
		nodes = append(nodes, learnedSkillNode(fmt.Sprintf("agents/alpha/skills/s%02d", idx), "Filler", nil))
	}
	rows := skillRowsFor(t, nodes...)
	learned := 0
	for _, row := range rows {
		switch row.Origin {
		case skillOriginLearned:
			learned++
		case skillOriginInstalled:
			if row.Offered {
				t.Fatalf("installed ship is offered although the shared ship wins in the whole list: %+v", rows)
			}
		}
	}
	if learned != 50 {
		t.Fatalf("%d learned rows listed, want the page of 50", learned)
	}
}

func TestSkillListJSONOffersEachAgentItsOwnPrivateSkill(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rows := skillRowsFor(
		t,
		learnedSkillNode("agents/alpha/skills/alpha", "Alpha", nil),
		learnedSkillNode("agents/beta/skills/alpha", "Beta", nil),
	)
	if len(rows) != 2 {
		t.Fatalf("rows = %+v, want both private skills", rows)
	}
	for _, row := range rows {
		if !row.Offered {
			t.Fatalf("%s is not offered although its agent loads it, in %+v", row.Name, rows)
		}
	}
}

func TestSkillListJSONKeepsASharedSkillBesideTheAgentPrivateOnesOfItsName(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeInstalledSkill(t, home, "alpha", "---\nname: alpha\ndescription: Installed\n---\nbody\n")
	rows := skillRowsFor(
		t,
		learnedSkillNode("agents/alpha/skills/alpha", "Alpha", nil),
		learnedSkillNode("agents/beta/skills/alpha", "Beta", nil),
		learnedSkillNode("projects/p/skills/shared", "Shared", nil),
		learnedSkillNode("agents/alpha/skills/shared", "Private", nil),
	)
	offered := make(map[string]bool, len(rows))
	for _, row := range rows {
		offered[row.Origin+"/"+row.Name] = row.Offered
	}
	want := map[string]bool{
		skillOriginLearned + "/agents/alpha/skills/alpha":  true,
		skillOriginLearned + "/agents/beta/skills/alpha":   true,
		skillOriginLearned + "/projects/p/skills/shared":   true,
		skillOriginLearned + "/agents/alpha/skills/shared": true,
		skillOriginInstalled + "/alpha":                    true,
	}
	for key, value := range want {
		if offered[key] != value {
			t.Fatalf("offered[%q] = %v, want %v in %+v", key, offered[key], value, rows)
		}
	}
}

func listSkillsJSON(ctx context.Context, mem contracts.Memory, cfg *config.Config, input contracts.Input) (contracts.Result, error) {
	rows, err := skillRowsOf(ctx, mem, cfg, input)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(cli.Rows(rows)), nil
}

func listSkillsJSONFromDisk(ctx context.Context, mem contracts.Memory, input contracts.Input) (contracts.Result, error) {
	rows, err := skillRowsOf(ctx, mem, loadSkillConfig(), input)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(cli.Rows(rows)), nil
}

func renderJSONResult(res contracts.Result) (string, error) {
	return cli.Render(clitext.NewMessages(), res, nil, true, i18n.English)
}
