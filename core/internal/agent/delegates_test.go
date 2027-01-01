package agent

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestRosterProjectsAgents(t *testing.T) {
	root := t.TempDir()
	st := NewStore(root)
	if _, err := st.Create(CreateSpec{Name: "cedar", Backend: "cedar", Tags: []string{"refactor", "tests"}}); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	got := delegatesOf(root).Agents()
	if len(got) != 1 {
		t.Fatalf("want 1 agent, got %d (%+v)", len(got), got)
	}
	a := got[0]
	if a.Name != "cedar" || a.Backend != "cedar" || len(a.Tags) != 2 {
		t.Fatalf("bad projection: %+v", a)
	}
}

func TestRosterEmptyWhenNoRoot(t *testing.T) {
	got := delegatesOf(filepath.Join(t.TempDir(), "absent")).Agents()
	if len(got) != 0 {
		t.Fatalf("missing root must yield empty roster, got %+v", got)
	}
}

func TestRosterLocalizesWhyAnAgentsWorkerRolesAreRefused(t *testing.T) {
	root := t.TempDir()
	store := NewStore(root)
	malformed, err := store.Create(CreateSpec{Name: "malformed", Backend: "cedar"})
	if err != nil {
		t.Fatalf("seed malformed agent: %v", err)
	}
	if err = os.WriteFile(filepath.Join(malformed.Home, "worker-models"), []byte("research gum-mini\n"), 0o644); err != nil {
		t.Fatalf("write worker-models: %v", err)
	}
	unreadable, err := store.Create(CreateSpec{Name: "unreadable", Backend: "cedar"})
	if err != nil {
		t.Fatalf("seed unreadable agent: %v", err)
	}
	if err = os.Mkdir(filepath.Join(unreadable.Home, "worker-models"), 0o755); err != nil {
		t.Fatalf("make unreadable worker-models: %v", err)
	}
	fr := unreadableCauses(t, root, i18n.French)
	if want := "worker-models de l'agent malformed, ligne 1 : attendu rôle=modèle"; fr["malformed"] != want {
		t.Fatalf("French cause of the malformed line = %q, want %q", fr["malformed"], want)
	}
	if want := "worker-models de l'agent unreadable ne se lit pas : c'est un répertoire"; fr["unreadable"] != want {
		t.Fatalf("French cause of the unreadable file = %q, want %q", fr["unreadable"], want)
	}
	en := unreadableCauses(t, root, i18n.English)
	if want := "worker-models of agent malformed, line 1: expected role=model"; en["malformed"] != want {
		t.Fatalf("English cause of the malformed line = %q, want %q", en["malformed"], want)
	}
	if want := "worker-models of agent unreadable cannot be read: it is a directory"; en["unreadable"] != want {
		t.Fatalf("English cause of the unreadable file = %q, want %q", en["unreadable"], want)
	}
	for lang, causes := range map[string]map[string]string{"French": fr, "English": en} {
		for name, cause := range causes {
			if strings.Contains(cause, root) {
				t.Fatalf("%s cause of %s carries the agent home: %q", lang, name, cause)
			}
		}
	}
}

func TestRosterKeepsAnAgentWhoseWorkerRolesCannotBeRead(t *testing.T) {
	root := t.TempDir()
	seedBrokenAndHealthyRoles(t, root)

	rows, unreadable := delegatesOf(root).AgentsAndUnreadableWorkerRoles(i18n.English)
	if cause := unreadable["broken"]; !strings.Contains(cause, "worker-models") {
		t.Fatalf("unreadable worker-models must carry its cause to the block, got %q", cause)
	}
	if _, flagged := unreadable["healthy"]; flagged {
		t.Fatalf("healthy agent flagged as unreadable: %v", unreadable)
	}
	assertRoleRows(t, rows, "broken", make(map[string]string))
	assertRoleRows(t, rows, "healthy", map[string]string{"research": "gum-mini"})
}

func TestRosterReadsRowsAndCausesFromOneStoreReading(t *testing.T) {
	root := t.TempDir()
	seedBrokenAndHealthyRoles(t, root)

	rows, unreadable := delegatesOf(root).AgentsAndUnreadableWorkerRoles(i18n.English)
	if len(unreadable) != 1 || !strings.Contains(unreadable["broken"], "worker-models of agent broken") {
		t.Fatalf("causes of the same reading = %v, want exactly the broken agent", unreadable)
	}
	assertRoleRows(t, rows, "healthy", map[string]string{"research": "gum-mini"})
	plain := 0
	for _, row := range rows {
		if row.Name == "broken" && row.Role == "" {
			plain++
		}
	}
	if plain != 1 {
		t.Fatalf("broken agent has %d plain rows in the same reading, want 1", plain)
	}
}

func TestRosterJournalsAnUnreadableAgentsRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "agents")
	if err := os.WriteFile(root, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("seed agents root as a file: %v", err)
	}
	var journal bytes.Buffer
	delegates := delegatesOf(root)
	delegates.Log = slog.New(slog.NewTextHandler(&journal, nil))

	rows, causes := delegates.AgentsAndUnreadableWorkerRoles(i18n.English)
	if rows != nil || causes != nil {
		t.Fatalf("unreadable root must offer no agent, got rows %v causes %v", rows, causes)
	}
	if !strings.Contains(journal.String(), "agent roster unreadable") {
		t.Fatalf("unreadable root left no journal line, got %q", journal.String())
	}
}

func seedBrokenAndHealthyRoles(t *testing.T, root string) {
	t.Helper()
	store := NewStore(root)
	broken, err := store.Create(CreateSpec{Name: "broken", Backend: "cedar"})
	if err != nil {
		t.Fatalf("seed broken agent: %v", err)
	}
	if err = os.Mkdir(filepath.Join(broken.Home, "worker-models"), 0o755); err != nil {
		t.Fatalf("make unreadable worker-models: %v", err)
	}
	healthy, err := store.Create(CreateSpec{Name: "healthy", Backend: "cedar"})
	if err != nil {
		t.Fatalf("seed healthy agent: %v", err)
	}
	if err = os.WriteFile(filepath.Join(healthy.Home, "worker-models"), []byte("research=gum-mini\n"), 0o644); err != nil {
		t.Fatalf("write worker-models: %v", err)
	}
}

func assertRoleRows(t *testing.T, rows []contracts.AgentInfo, name string, want map[string]string) {
	t.Helper()
	got := make(map[string]string)
	for _, row := range rows {
		if row.Name == name && row.Role != "" {
			got[row.Role] = row.Model
		}
	}
	if len(got) != len(want) {
		t.Fatalf("role rows of %s = %v, want %v", name, got, want)
	}
	for role, model := range want {
		if got[role] != model {
			t.Fatalf("role rows of %s = %v, want %v", name, got, want)
		}
	}
}

func delegatesOf(root string) Delegates {
	return Delegates{Store: NewStore(root), Messages: clitext.NewMessages(), Log: slog.New(slog.DiscardHandler)}
}

func unreadableCauses(t *testing.T, root string, lang i18n.Language) map[string]string {
	t.Helper()
	_, causes := delegatesOf(root).AgentsAndUnreadableWorkerRoles(lang)
	return causes
}

func TestRosterReportsTheCauseOfUnreadableWorkerRoles(t *testing.T) {
	root := t.TempDir()
	store := NewStore(root)
	broken, err := store.Create(CreateSpec{Name: "broken", Backend: "cedar"})
	if err != nil {
		t.Fatalf("seed broken: %v", err)
	}
	if err = os.Mkdir(filepath.Join(broken.Home, "worker-models"), 0o755); err != nil {
		t.Fatalf("make unreadable worker-models: %v", err)
	}
	if _, err = store.Create(CreateSpec{Name: "scripter", Backend: "cedar"}); err != nil {
		t.Fatalf("seed scripter: %v", err)
	}

	causes := unreadableCauses(t, root, i18n.English)
	if len(causes) != 1 || !strings.Contains(causes["broken"], "worker-models of agent broken") {
		t.Fatalf("unreadable causes = %v, want exactly the broken agent", causes)
	}
}

func TestRosterAgentsListsOneRowPerReadableRole(t *testing.T) {
	root := t.TempDir()
	store := NewStore(root)
	scripter, err := store.Create(CreateSpec{Name: "scripter", Backend: "cedar", Tags: []string{"script"}})
	if err != nil {
		t.Fatalf("seed scripter: %v", err)
	}
	if err = os.WriteFile(filepath.Join(scripter.Home, "worker-models"), []byte("research=gum-mini\naudit=gum-big\n"), 0o644); err != nil {
		t.Fatalf("write worker-models: %v", err)
	}
	broken, err := store.Create(CreateSpec{Name: "broken", Backend: "cedar"})
	if err != nil {
		t.Fatalf("seed broken: %v", err)
	}
	if err = os.Mkdir(filepath.Join(broken.Home, "worker-models"), 0o755); err != nil {
		t.Fatalf("make unreadable worker-models: %v", err)
	}

	var rows []contracts.AgentInfo
	for _, row := range delegatesOf(root).Agents() {
		if row.Name == "scripter" || row.Name == "broken" {
			rows = append(rows, row)
		}
	}
	want := []contracts.AgentInfo{
		{Name: "broken", Backend: "cedar"},
		{Name: "scripter", Backend: "cedar", Tags: []string{"script"}},
		{Name: "scripter", Backend: "cedar", Tags: []string{"script"}, Role: "audit", Model: "gum-big"},
		{Name: "scripter", Backend: "cedar", Tags: []string{"script"}, Role: "research", Model: "gum-mini"},
	}
	if len(rows) != len(want) {
		t.Fatalf("roster rows = %+v, want %+v", rows, want)
	}
	for idx := range want {
		if rows[idx].Name != want[idx].Name || rows[idx].Role != want[idx].Role || rows[idx].Model != want[idx].Model {
			t.Fatalf("row %d = %+v, want %+v", idx, rows[idx], want[idx])
		}
	}
}
