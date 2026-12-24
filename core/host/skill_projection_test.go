package host

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
)

func createHostSkillOwnedBy(t *testing.T, libraryDir, name, person string) {
	t.Helper()
	by, err := skilllibrary.NewAuthor("local")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := skilllibrary.NewOwner(skilllibrary.OwnerPerson, person)
	if err != nil {
		t.Fatal(err)
	}
	content := fstest.MapFS{"SKILL.md": {Data: []byte("---\nname: " + name + "\ndescription: " + name + " skill\n---\nbody\n")}}
	spec := skilllibrary.Spec{Name: name, Owner: owner, Source: skilllibrary.SourceCreated}
	if _, _, err := skilllibrary.Open(libraryDir, nil).Create(t.Context(), spec, by, content, "", nil); err != nil {
		t.Fatal(err)
	}
}

func projectedSkillFile(t *testing.T, root string) string {
	t.Helper()
	dirs := declaration.SkillsDirs()
	if len(dirs) == 0 {
		t.Fatal("no backend declares a skills directory")
	}
	return filepath.Join(root, dirs[0], "web", "SKILL.md")
}

func newProjectionState(t *testing.T) (string, string) {
	t.Helper()
	statePath := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(statePath)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c1", Agent: "builder"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetSkillAgentUse("builder", state.SkillActivation{Name: "web"}, true); err != nil {
		t.Fatal(err)
	}
	return statePath, t.TempDir()
}

func TestSkillProjectionSyncProjectsTheActiveSkillOfTheSession(t *testing.T) {
	statePath, sessionDir := newProjectionState(t)
	createHostLibrarySkill(t, skillLibraryRoot(statePath), "web")
	if _, err := SkillProjectionSync(t.Context(), statePath, sessionDir, "lead")(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(projectedSkillFile(t, EnsureSkillProjectionRoot(discardLogger(), statePath, "lead"))); err != nil {
		t.Fatalf("active skill not projected: %v", err)
	}
}

func TestSkillProjectionSyncNeverProjectsASkillTheSessionCannotSee(t *testing.T) {
	statePath, sessionDir := newProjectionState(t)
	createHostSkillOwnedBy(t, skillLibraryRoot(statePath), "web", "someone-else")
	report, err := SkillProjectionSync(t.Context(), statePath, sessionDir, "lead")()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(projectedSkillFile(t, EnsureSkillProjectionRoot(discardLogger(), statePath, "lead"))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("skill the session cannot see was projected, stat err = %v", err)
	}
	if !slices.Equal(report.Unseen, []string{"web"}) {
		t.Fatalf("unseen = %v, want the skill the session cannot see reported by name", report.Unseen)
	}
}

func TestSkillProjectionSyncSetsAsideACopyChangedByHandWhenItsSkillStops(t *testing.T) {
	statePath, sessionDir := newProjectionState(t)
	createHostLibrarySkill(t, skillLibraryRoot(statePath), "web")
	sync := SkillProjectionSync(t.Context(), statePath, sessionDir, "lead")
	if _, err := sync(); err != nil {
		t.Fatal(err)
	}
	root := EnsureSkillProjectionRoot(discardLogger(), statePath, "lead")
	copied := projectedSkillFile(t, root)
	if err := os.WriteFile(copied, []byte("by hand"), 0o600); err != nil {
		t.Fatal(err)
	}
	live, err := state.ReadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = live.SetSkillAgentUse("builder", state.SkillActivation{Name: "web"}, false); err != nil {
		t.Fatal(err)
	}
	report, err := sync()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(report.SetAside, []string{".kept/lead/web-1"}) || len(report.Diverged) != 0 {
		t.Fatalf("set aside = %v, diverged = %v, want the hand-changed copy set aside", report.SetAside, report.Diverged)
	}
	if _, err := os.Stat(copied); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("hand-changed copy still in the provider directory, stat err = %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(skillProjectionBase(statePath), ".kept", "lead", "web-1", "SKILL.md")); err != nil || string(data) != "by hand" {
		t.Fatalf("set-aside copy is not the hand-changed one: %q, %v", data, err)
	}
}

func TestEnsureSkillProjectionRootCreatesTheDeclaredSkillDirectories(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	root := EnsureSkillProjectionRoot(discardLogger(), statePath, "lead")
	if root == "" {
		t.Fatal("no projection root for a local session name")
	}
	for _, dir := range declaration.SkillsDirs() {
		if info, err := os.Stat(filepath.Join(root, dir)); err != nil || !info.IsDir() {
			t.Fatalf("declared skill directory %s not created before the backend starts: %v", dir, err)
		}
	}
}

func TestEnsureSkillProjectionRootLogsTheCauseWhenItCannotBeMade(t *testing.T) {
	stateDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(stateDir, skillProjectionDir), []byte("a file"), 0o600); err != nil {
		t.Fatal(err)
	}
	var logged bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logged, nil))
	if root := EnsureSkillProjectionRoot(log, filepath.Join(stateDir, "state.json"), "lead"); root != "" {
		t.Fatalf("root = %q when the projection directory is a file", root)
	}
	if !strings.Contains(logged.String(), "not a directory") {
		t.Fatalf("log = %q, want the cause of the failure", logged.String())
	}
}

func TestEnsureSkillProjectionRootRefusesASessionNameThatIsNotLocal(t *testing.T) {
	if root := EnsureSkillProjectionRoot(discardLogger(), filepath.Join(t.TempDir(), "state.json"), "../escape"); root != "" {
		t.Fatalf("root = %q for a session name that leaves the projection directory", root)
	}
}

func TestApplyBackendRequestHandsTheLibraryRootToTheBackend(t *testing.T) {
	settings := make(map[string]string)
	applyBackendRequest(settings, BackendRequest{LibraryRoot: "/state/skill-projection/lead"}, modelRoute{})
	if got := settings["library-root"]; got != "/state/skill-projection/lead" {
		t.Fatalf("library-root = %q, want the session's projection root", got)
	}
}

func createHostSkillOwnedByOrg(t *testing.T, libraryDir, name, org string) {
	t.Helper()
	by, err := skilllibrary.NewAuthor("local")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := skilllibrary.NewOwner(skilllibrary.OwnerOrg, org)
	if err != nil {
		t.Fatal(err)
	}
	content := fstest.MapFS{"SKILL.md": {Data: []byte("---\nname: " + name + "\ndescription: " + name + " skill\n---\nbody\n")}}
	spec := skilllibrary.Spec{Name: name, Owner: owner, Source: skilllibrary.SourceCreated}
	if _, _, err := skilllibrary.Open(libraryDir, nil).Create(t.Context(), spec, by, content, "", nil); err != nil {
		t.Fatal(err)
	}
}

func TestSkillProjectionSyncDropsTheCopyOfASkillWhosePersonLeftTheOrganisation(t *testing.T) {
	statePath, sessionDir := newProjectionState(t)
	live, err := state.ReadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if err = live.CreateOrg("vsk", authz.LocalPersonID); err != nil {
		t.Fatal(err)
	}
	digest := organisation.InviteDigest("second-admin")
	if err = live.IssueInvite("vsk", organisation.RoleAdmin, authz.LocalPersonID, digest, time.Now().Add(time.Hour), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, _, err = live.AcceptInvite(digest, "second-admin", time.Now()); err != nil {
		t.Fatal(err)
	}
	createHostSkillOwnedByOrg(t, skillLibraryRoot(statePath), "web", "vsk")
	sync := SkillProjectionSync(t.Context(), statePath, sessionDir, "lead")
	if _, err = sync(); err != nil {
		t.Fatal(err)
	}
	copied := projectedSkillFile(t, EnsureSkillProjectionRoot(discardLogger(), statePath, "lead"))
	if _, err = os.Stat(copied); err != nil {
		t.Fatalf("org skill not projected before the departure: %v", err)
	}
	live, err = state.ReadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if err = live.RemoveOrgMember("vsk", authz.LocalPersonID); err != nil {
		t.Fatal(err)
	}
	report, err := sync()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(copied); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("provider directory still holds the skill after the person left, stat err = %v", err)
	}
	if len(report.SetAside) != 0 || len(report.Diverged) != 0 {
		t.Fatalf("clean copy reported as set aside %v or diverged %v", report.SetAside, report.Diverged)
	}
}
