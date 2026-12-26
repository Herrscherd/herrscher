package host

import (
	"bytes"
	"context"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func leadForRoles() state.Session {
	lead := leadSession()
	lead.Person = authz.LocalPersonID
	return lead
}

func roleWorld(lifecycle coordinatedLifecycle, target agent.Agent) *coordinationWorld {
	world := newCoordinationWorld(lifecycle, leadForRoles())
	world.hire(target)
	return world
}

func TestDelegateAsRoleRefusesEachMalformedWorkerModelsLineInBothLanguages(t *testing.T) {
	cases := []struct {
		reason agent.WorkerModelsReason
		en     string
		fr     string
	}{
		{agent.WorkerModelsMissingSeparator, "worker-models of agent scripter, line 2: expected role=model", "worker-models de l'agent scripter, ligne 2 : attendu rôle=modèle"},
		{agent.WorkerModelsInvalidRole, "worker-models of agent scripter, line 2: a role is lowercase", "worker-models de l'agent scripter, ligne 2 : un rôle est fait de minuscules"},
		{agent.WorkerModelsInvalidModel, "worker-models of agent scripter, line 2: the model is missing", "worker-models de l'agent scripter, ligne 2 : le modèle est absent"},
		{agent.WorkerModelsDuplicateRole, "worker-models of agent scripter, line 2: this role is already set above", "worker-models de l'agent scripter, ligne 2 : ce rôle est déjà défini plus haut"},
	}
	for _, tc := range cases {
		lifecycle := &fakeLifecycle{}
		target := agent.Agent{
			Name:            "scripter",
			Backend:         "cedar",
			WorkerModelsErr: &agent.WorkerModelsError{Path: "worker-models", Line: 2, Reason: tc.reason},
		}
		world := roleWorld(lifecycle, target)

		_, err := world.coordinator().Delegate(t.Context(), contracts.DelegateRequest{
			FromSession: "lead", ToAgent: "scripter/research", Task: "lis",
		})
		if err == nil {
			t.Fatalf("reason %s must refuse the delegation", tc.reason)
		}
		if lifecycle.created != 0 || len(world.journal.events) != 0 {
			t.Fatalf("reason %s must create nothing: created %d events %v", tc.reason, lifecycle.created, world.journal.events)
		}
		if got := errorText(clitext.NewMessages(), i18n.English, err); !strings.Contains(got, tc.en) {
			t.Fatalf("English error for %s = %q, want it to contain %q", tc.reason, got, tc.en)
		}
		if got := errorText(clitext.NewMessages(), i18n.French, err); !strings.Contains(got, tc.fr) {
			t.Fatalf("French error for %s = %q, want it to contain %q", tc.reason, got, tc.fr)
		}
	}
}

func TestDelegateAsRoleRefusesAnUnreadableWorkerModelsWithItsCause(t *testing.T) {
	lifecycle := &fakeLifecycle{}
	target := agent.Agent{
		Name:            "scripter",
		Backend:         "cedar",
		WorkerModelsErr: &agent.WorkerModelsError{Path: "worker-models", Err: &fs.PathError{Op: "open", Path: "worker-models", Err: fs.ErrPermission}},
	}
	world := roleWorld(lifecycle, target)

	_, err := world.coordinator().Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/research", Task: "lis",
	})
	if err == nil {
		t.Fatal("an unreadable worker-models file must refuse the role delegation")
	}
	if lifecycle.created != 0 || len(world.journal.events) != 0 {
		t.Fatalf("unreadable roles must create nothing: created %d events %v", lifecycle.created, world.journal.events)
	}
	if got := errorText(clitext.NewMessages(), i18n.English, err); !strings.Contains(got, "worker-models of agent scripter cannot be read: permission denied") {
		t.Fatalf("English error does not name the agent and cause: %q", got)
	}
	if got := errorText(clitext.NewMessages(), i18n.French, err); !strings.Contains(got, "worker-models de l'agent scripter ne se lit pas : permission refusée") {
		t.Fatalf("French error does not name the agent and cause: %q", got)
	}
}

func refusedWorkerModelsCause(t *testing.T, seed func(t *testing.T, home string)) error {
	t.Helper()
	store := agent.NewStore(t.TempDir())
	created, err := store.Create(agent.CreateSpec{Name: "scripter", Backend: "cedar"})
	if err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	seed(t, created.Home)
	got, ok := store.Get("scripter")
	if !ok || got.WorkerModelsErr == nil {
		t.Fatal("a broken worker-models must be refused")
	}
	return got.WorkerModelsErr
}

func seedWorkerModelsDirectory(t *testing.T, home string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(home, "worker-models"), 0o755); err != nil {
		t.Fatalf("make worker-models directory: %v", err)
	}
}

func seedWorkerModelsDanglingLink(t *testing.T, home string) {
	t.Helper()
	target := filepath.Join(t.TempDir(), "absent")
	if err := os.Symlink(target, filepath.Join(home, "worker-models")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symbolic link creation is not permitted in this Windows session: %v", err)
		}
		t.Fatalf("make dangling worker-models link: %v", err)
	}
}

func TestUnreadableWorkerModelsCauseIsLocalizedAndCarriesNoOSText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent", "worker-models")
	cases := []struct {
		name, en, fr string
		cause        func(t *testing.T) error
	}{
		{
			name: "permission",
			cause: func(*testing.T) error {
				return &agent.WorkerModelsError{Path: path, Err: &fs.PathError{Op: "open", Path: path, Err: fs.ErrPermission}}
			},
			en: "worker-models of agent scripter cannot be read: permission denied",
			fr: "worker-models de l'agent scripter ne se lit pas : permission refusée",
		},
		{
			name: "directory",
			cause: func(t *testing.T) error {
				t.Helper()
				return refusedWorkerModelsCause(t, seedWorkerModelsDirectory)
			},
			en: "worker-models of agent scripter cannot be read: it is a directory",
			fr: "worker-models de l'agent scripter ne se lit pas : c'est un répertoire",
		},
		{
			name: "dangling link",
			cause: func(t *testing.T) error {
				t.Helper()
				return refusedWorkerModelsCause(t, seedWorkerModelsDanglingLink)
			},
			en: "worker-models of agent scripter cannot be read: its link points to nothing",
			fr: "worker-models de l'agent scripter ne se lit pas : son lien ne mène à rien",
		},
		{
			name: "generic",
			cause: func(*testing.T) error {
				return &agent.WorkerModelsError{Path: path, Err: &fs.PathError{Op: "read", Path: path, Err: syscall.EIO}}
			},
			en: "worker-models of agent scripter cannot be read",
			fr: "worker-models de l'agent scripter ne se lit pas",
		},
		{
			name: "unknown reason without an OS error",
			cause: func(*testing.T) error {
				return &agent.WorkerModelsError{Path: path, Line: 2, Reason: agent.WorkerModelsReason("unknown")}
			},
			en: "worker-models of agent scripter cannot be read",
			fr: "worker-models de l'agent scripter ne se lit pas",
		},
		{
			name: "untyped cause carrying OS text",
			cause: func(*testing.T) error {
				return &fs.PathError{Op: "read", Path: path, Err: syscall.EIO}
			},
			en: "worker-models of agent scripter cannot be read",
			fr: "worker-models de l'agent scripter ne se lit pas",
		},
	}
	messages := clitext.NewMessages()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			refusal := &workerModelsError{messages: messages, Agent: "scripter", Cause: tc.cause(t)}
			english := refusal.Phrase(messages, i18n.English)
			if english != tc.en {
				t.Fatalf("cause in English = %q, want %q", english, tc.en)
			}
			french := refusal.Phrase(messages, i18n.French)
			if french != tc.fr {
				t.Fatalf("cause in French = %q, want %q", french, tc.fr)
			}
			for _, text := range []string{english, french} {
				if strings.Contains(text, path) || strings.Contains(text, "input/output error") {
					t.Fatalf("cause carries OS text or the path: %q", text)
				}
			}
		})
	}
}

func TestRoleModelRefusedByValidateModelChoiceCreatesNothing(t *testing.T) {
	registerPlugins(t, fakePlugins())
	models := listedModels(t, fakePlugins())
	created := 0
	h := hubRunning(t, []string{nsSession, "create"}, func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
		if err := models.CheckChoice(ctx, contracts.Default.Backends(), in.Args["vendor"], in.Args["model"]); err != nil {
			return contracts.Result{}, err
		}
		created++
		return contracts.DataResult(in.Args["name"]), nil
	})
	world := roleWorld(h, agent.Agent{Name: "scripter", Backend: "beta", WorkerModels: map[string]string{"research": "a-native"}})

	_, err := world.coordinator().Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/research", Task: "lis",
	})
	if err == nil {
		t.Fatal("a role model of another backend must be refused")
	}
	if created != 0 || len(world.journal.events) != 0 {
		t.Fatalf("refused role must create no session: created %d events %v", created, world.journal.events)
	}
	if got := errorText(clitext.NewMessages(), i18n.English, err); !strings.Contains(got, `model "a-native" belongs to backend "alpha"`) {
		t.Fatalf("English error does not name the owner backend: %q", got)
	}
	if got := errorText(clitext.NewMessages(), i18n.French, err); !strings.Contains(got, "le modèle « a-native » appartient au backend « alpha »") {
		t.Fatalf("French error does not name the owner backend: %q", got)
	}
}

func TestRoleModelReachesSessionCreationThroughTheHub(t *testing.T) {
	var got contracts.Input
	h := hubWith(t, []string{nsSession, "create"}, &got)

	_, err := h.CreateCoordinated(context.Background(), contracts.CreateSession{Name: "lead-scripter", Agent: "scripter", Parent: "lead"}, "cedar", "gum-mini")
	if err != nil {
		t.Fatalf("create coordinated: %v", err)
	}
	if got.Args["vendor"] != "cedar" || got.Args["model"] != "gum-mini" {
		t.Fatalf("session creation args vendor/model = %q/%q, want cedar/gum-mini", got.Args["vendor"], got.Args["model"])
	}
}

func TestDelegatedRoleWorkerCarriesItsModelThroughTheRealHub(t *testing.T) {
	var got contracts.Input
	h := hubWith(t, []string{nsSession, "create"}, &got)
	world := roleWorld(h, agent.Agent{Name: "scripter", Backend: "cedar", WorkerModels: map[string]string{"research": "gum-mini"}})

	worker, err := world.coordinator().Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/research", Task: "lis",
	})
	if err != nil {
		t.Fatalf("delegate as role through the hub: %v", err)
	}
	if got.Args["name"] != worker || got.Args["vendor"] != "cedar" || got.Args["model"] != "gum-mini" {
		t.Fatalf("hub received name/vendor/model = %q/%q/%q, want %q/cedar/gum-mini", got.Args["name"], got.Args["vendor"], got.Args["model"], worker)
	}
	if got.Args[paramAgent] != "scripter" {
		t.Fatalf("hub received agent %q, want scripter", got.Args[paramAgent])
	}
}

func TestRosterLocalizesWhyAnAgentsWorkerRolesAreRefused(t *testing.T) {
	root := t.TempDir()
	store := agent.NewStore(root)
	malformed, err := store.Create(agent.CreateSpec{Name: "malformed", Backend: "cedar"})
	if err != nil {
		t.Fatalf("seed malformed agent: %v", err)
	}
	if err = os.WriteFile(filepath.Join(malformed.Home, "worker-models"), []byte("research gum-mini\n"), 0o644); err != nil {
		t.Fatalf("write worker-models: %v", err)
	}
	unreadable, err := store.Create(agent.CreateSpec{Name: "unreadable", Backend: "cedar"})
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

	rows, unreadable := rosterAt(t, root).AgentsAndUnreadableWorkerRoles(i18n.English)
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

	rows, unreadable := rosterAt(t, root).AgentsAndUnreadableWorkerRoles(i18n.English)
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
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&journal, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	rows, causes := rosterAt(t, root).AgentsAndUnreadableWorkerRoles(i18n.English)
	if rows != nil || causes != nil {
		t.Fatalf("unreadable root must offer no agent, got rows %v causes %v", rows, causes)
	}
	if !strings.Contains(journal.String(), "agent roster unreadable") {
		t.Fatalf("unreadable root left no journal line, got %q", journal.String())
	}
}

func seedBrokenAndHealthyRoles(t *testing.T, root string) {
	t.Helper()
	store := agent.NewStore(root)
	broken, err := store.Create(agent.CreateSpec{Name: "broken", Backend: "cedar"})
	if err != nil {
		t.Fatalf("seed broken agent: %v", err)
	}
	if err = os.Mkdir(filepath.Join(broken.Home, "worker-models"), 0o755); err != nil {
		t.Fatalf("make unreadable worker-models: %v", err)
	}
	healthy, err := store.Create(agent.CreateSpec{Name: "healthy", Backend: "cedar"})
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

type rosterWithCauses interface {
	AgentsAndUnreadableWorkerRoles(i18n.Language) ([]contracts.AgentInfo, map[string]string)
}

func rosterAt(t *testing.T, root string) rosterWithCauses {
	t.Helper()
	roster, ok := NewRoster(clitext.NewMessages(), root).(rosterWithCauses)
	if !ok {
		t.Fatal("roster does not expose worker roles with their causes")
	}
	return roster
}

func unreadableCauses(t *testing.T, root string, lang i18n.Language) map[string]string {
	t.Helper()
	_, causes := rosterAt(t, root).AgentsAndUnreadableWorkerRoles(lang)
	return causes
}

func TestRosterReportsTheCauseOfUnreadableWorkerRoles(t *testing.T) {
	root := t.TempDir()
	store := agent.NewStore(root)
	broken, err := store.Create(agent.CreateSpec{Name: "broken", Backend: "cedar"})
	if err != nil {
		t.Fatalf("seed broken: %v", err)
	}
	if err = os.Mkdir(filepath.Join(broken.Home, "worker-models"), 0o755); err != nil {
		t.Fatalf("make unreadable worker-models: %v", err)
	}
	if _, err = store.Create(agent.CreateSpec{Name: "scripter", Backend: "cedar"}); err != nil {
		t.Fatalf("seed scripter: %v", err)
	}

	causes := unreadableCauses(t, root, i18n.English)
	if len(causes) != 1 || !strings.Contains(causes["broken"], "worker-models of agent broken") {
		t.Fatalf("unreadable causes = %v, want exactly the broken agent", causes)
	}
}

func TestRosterAgentsListsOneRowPerReadableRole(t *testing.T) {
	root := t.TempDir()
	store := agent.NewStore(root)
	scripter, err := store.Create(agent.CreateSpec{Name: "scripter", Backend: "cedar", Tags: []string{"script"}})
	if err != nil {
		t.Fatalf("seed scripter: %v", err)
	}
	if err = os.WriteFile(filepath.Join(scripter.Home, "worker-models"), []byte("research=gum-mini\naudit=gum-big\n"), 0o644); err != nil {
		t.Fatalf("write worker-models: %v", err)
	}
	broken, err := store.Create(agent.CreateSpec{Name: "broken", Backend: "cedar"})
	if err != nil {
		t.Fatalf("seed broken: %v", err)
	}
	if err = os.Mkdir(filepath.Join(broken.Home, "worker-models"), 0o755); err != nil {
		t.Fatalf("make unreadable worker-models: %v", err)
	}

	var rows []contracts.AgentInfo
	for _, row := range NewRoster(clitext.NewMessages(), root).Agents() {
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
