package host

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func providedTestState(t *testing.T, dir string) (*state.State, string) {
	t.Helper()
	statePath := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(statePath)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c1", Agent: "builder", Dir: dir}, nil); err != nil {
		t.Fatal(err)
	}
	for _, activation := range []skilllibrary.Activation{{Name: "web"}, {Name: "cond", Condition: "locked/ready.txt"}} {
		if _, err := st.SetSkillAgentUse("builder", activation, true); err != nil {
			t.Fatal(err)
		}
	}
	library := skillLibraryRoot(statePath)
	createHostLibrarySkill(t, library, "web")
	createHostLibrarySkill(t, library, "cond")
	return st, statePath
}

func lockedConditionDir(t *testing.T, dir string) string {
	t.Helper()
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locked, "ready.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	return locked
}

func TestProvidedKeepsAHealthySkillBesideAnUnknownCondition(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every directory, so no condition is unknown")
	}
	dir := t.TempDir()
	locked := lockedConditionDir(t, dir)
	_, statePath := providedTestState(t, dir)
	sync := SkillProjectionSync(t.Context(), statePath, dir, "lead")
	first, err := sync()
	if err != nil {
		t.Fatalf("first sync = %v, want none", err)
	}
	if first.Provided["web"] != 1 || first.Provided["cond"] != 1 {
		t.Fatalf("first Provided = %v, want web and cond at version 1", first.Provided)
	}
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	report, err := sync()
	if err == nil {
		t.Fatal("second sync = nil, want the unknown condition reported")
	}
	if report.Provided["web"] != 1 || report.Provided["cond"] != 1 {
		t.Fatalf("Provided beside an unknown condition = %v, want web and cond still provided", report.Provided)
	}
}

func TestProvidedLeavesOutAHandModifiedCopy(t *testing.T) {
	dir := t.TempDir()
	_, statePath := providedTestState(t, dir)
	sync := SkillProjectionSync(t.Context(), statePath, dir, "lead")
	if _, err := sync(); err != nil {
		t.Fatal(err)
	}
	copyOf := placedCopyOf(t, dir, "web")
	if err := os.WriteFile(copyOf, []byte("changed by hand"), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := sync()
	if err != nil {
		t.Fatal(err)
	}
	if _, held := report.Provided["web"]; held {
		t.Fatalf("Provided = %v, want the hand-modified web left out", report.Provided)
	}
	if report.Provided["cond"] != 1 {
		t.Fatalf("Provided = %v, want cond still provided", report.Provided)
	}
	if len(report.Diverged) == 0 {
		t.Fatal("Diverged is empty, want the hand-modified copy reported")
	}
}

func placedCopyOf(t *testing.T, dir, name string) string {
	t.Helper()
	var found string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && entry.Name() == "SKILL.md" && filepath.Base(filepath.Dir(path)) == name {
			found = path
		}
		return nil
	})
	if err != nil || found == "" {
		t.Fatalf("no placed copy of %s under %s: %v", name, dir, err)
	}
	return found
}
