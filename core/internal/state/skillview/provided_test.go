package skillview

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/skilltest"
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
	library := LibraryRoot(statePath)
	skilltest.Create(t, library, "web")
	skilltest.Create(t, library, "cond")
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
	t.Cleanup(func() {
		if err := os.Chmod(locked, 0o700); err != nil {
			t.Errorf("restore %s: %v", locked, err)
		}
	})
	return locked
}

func TestProvidedKeepsAHealthySkillBesideAnUnknownCondition(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every directory, so no condition is unknown")
	}
	dir := t.TempDir()
	locked := lockedConditionDir(t, dir)
	_, statePath := providedTestState(t, dir)
	sync := ProjectionSync(t.Context(), statePath, dir, "lead")
	first, err := sync()
	if err != nil {
		t.Fatalf("first sync = %v, want none", err)
	}
	if first.Provided["web"] != 1 || first.Provided["cond"] != 1 {
		t.Fatalf("first Provided = %v, want web and cond at version 1", first.Provided)
	}
	if chmodErr := os.Chmod(locked, 0o000); chmodErr != nil {
		t.Fatal(chmodErr)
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
	lockedConditionDir(t, dir)
	_, statePath := providedTestState(t, dir)
	sync := ProjectionSync(t.Context(), statePath, dir, "lead")
	if _, err := sync(); err != nil {
		t.Fatal(err)
	}
	copyOf := projectedSkillFile(t, EnsureProjectionRoot(slog.New(slog.DiscardHandler), statePath, "lead"))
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

func TestProvidedLeavesOutAHandModifiedCopyWhoseConditionIsUnknown(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every directory, so no condition is unknown")
	}
	dir := t.TempDir()
	locked := lockedConditionDir(t, dir)
	_, statePath := providedTestState(t, dir)
	sync := ProjectionSync(t.Context(), statePath, dir, "lead")
	if _, err := sync(); err != nil {
		t.Fatal(err)
	}
	root := EnsureProjectionRoot(slog.New(slog.DiscardHandler), statePath, "lead")
	edited := filepath.Join(root, declaration.SkillsDirs()[0], "cond", "SKILL.md")
	if err := os.WriteFile(edited, []byte("changed by hand"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	report, err := sync()
	if err == nil {
		t.Fatal("sync = nil, want the unknown condition reported")
	}
	if _, held := report.Provided["cond"]; held || report.Provided["web"] != 1 {
		t.Fatalf("Provided = %v, want web alone, without the hand-modified cond", report.Provided)
	}
}
