package agent

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func writeSkillsBudget(t *testing.T, root, name, content string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, skillsBudgetFile), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSkillsBudgetAbsentAgentDirectoryMeansOff(t *testing.T) {
	root := t.TempDir()
	got, err := NewStore(root).SkillsBudget("alpha")
	if err != nil || got != (SkillsBudget{}) {
		t.Fatalf("an agent without a directory must have no budget, got %+v, %v", got, err)
	}
}

func TestSkillsBudgetAbsentAgentsRootMeansOff(t *testing.T) {
	root := filepath.Join(t.TempDir(), "agents")
	got, err := NewStore(root).SkillsBudget("alpha")
	if err != nil || got != (SkillsBudget{}) {
		t.Fatalf("an absent agents root must have no budget, got %+v, %v", got, err)
	}
}

func TestSkillsBudgetAbsentFileMeansOff(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "alpha"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := NewStore(root).SkillsBudget("alpha")
	if err != nil || got != (SkillsBudget{}) {
		t.Fatalf("an agent without the file must have no budget, got %+v, %v", got, err)
	}
}

func TestSkillsBudgetReadsBothCaps(t *testing.T) {
	root := t.TempDir()
	writeSkillsBudget(t, root, "alpha", `{"menuTokens": 300, "expansionTokens": 2000}`)
	got, err := NewStore(root).SkillsBudget("alpha")
	if err != nil {
		t.Fatalf("SkillsBudget: %v", err)
	}
	if got != (SkillsBudget{MenuTokens: 300, ExpansionTokens: 2000}) {
		t.Fatalf("budget = %+v", got)
	}
}

func TestSkillsBudgetZeroFieldLeavesThatBlockUnbounded(t *testing.T) {
	root := t.TempDir()
	writeSkillsBudget(t, root, "alpha", `{"menuTokens": 300}`)
	got, err := NewStore(root).SkillsBudget("alpha")
	if err != nil || got != (SkillsBudget{MenuTokens: 300}) {
		t.Fatalf("a missing cap must read as zero, got %+v, %v", got, err)
	}
}

func TestSkillsBudgetRefusesBrokenFiles(t *testing.T) {
	cases := map[string]string{
		"not json":        `{not json`,
		"unknown field":   `{"menuToken": 300}`,
		"trailing data":   `{"menuTokens": 300} {}`,
		"negative menu":   `{"menuTokens": -1}`,
		"negative expand": `{"expansionTokens": -5}`,
		"wrong type":      `{"menuTokens": "300"}`,
	}
	for label, content := range cases {
		t.Run(label, func(t *testing.T) {
			root := t.TempDir()
			writeSkillsBudget(t, root, "alpha", content)
			_, err := NewStore(root).SkillsBudget("alpha")
			var broken *BudgetError
			if !errors.As(err, &broken) {
				t.Fatalf("%s must be a *BudgetError, got %v", label, err)
			}
			if broken.Name != "alpha" {
				t.Fatalf("the error must name the agent, got %q", broken.Name)
			}
		})
	}
}

func TestSkillsBudgetRejectsInvalidAgentName(t *testing.T) {
	_, err := NewStore(t.TempDir()).SkillsBudget("../escape")
	if _, ok := errors.AsType[*InvalidNameError](err); !ok {
		t.Fatalf("an invalid agent name must be refused before any read, got %v", err)
	}
}

func TestSkillsBudgetBrokenSymlinkIsRefusedNotTakenAsAbsent(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "alpha")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "gone", "budget.json"), filepath.Join(dir, skillsBudgetFile)); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, err := NewStore(root).SkillsBudget("alpha")
	broken, ok := errors.AsType[*BudgetError](err)
	if !ok {
		t.Fatalf("a dangling skills-budget link must be a *BudgetError, got %v", err)
	}
	if broken.Name != "alpha" || !errors.Is(broken, fs.ErrNotExist) {
		t.Fatalf("the error must name the agent and keep the missing target, got %+v", broken)
	}
}

func TestSkillsBudgetFollowsAWorkingSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "shared-budget.json")
	if err := os.WriteFile(target, []byte(`{"menuTokens": 300}`), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "alpha")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, skillsBudgetFile)); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	got, err := NewStore(root).SkillsBudget("alpha")
	if err != nil || got != (SkillsBudget{MenuTokens: 300}) {
		t.Fatalf("a skills-budget link to a valid file must be read, got %+v, %v", got, err)
	}
}

func TestSkillsBudgetDanglingAgentHomeIsRefusedNotTakenAsAbsent(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(filepath.Join(root, "gone"), filepath.Join(root, "alpha")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, err := NewStore(root).SkillsBudget("alpha")
	broken, ok := errors.AsType[*BudgetError](err)
	if !ok {
		t.Fatalf("a dangling agent home must be a *BudgetError, got %v", err)
	}
	if broken.Name != "alpha" || !broken.Directory || broken.Kind != BudgetSkills || !errors.Is(broken, fs.ErrNotExist) {
		t.Fatalf("the error must name the agent and keep the missing target, got %+v", broken)
	}
}

func TestSkillsBudgetDanglingAgentsRootIsRefusedNotTakenAsAbsent(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "agents")
	if err := os.Symlink(filepath.Join(parent, "gone"), root); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, err := NewStore(root).SkillsBudget("alpha")
	broken, ok := errors.AsType[*BudgetError](err)
	if !ok {
		t.Fatalf("a dangling agents root must be a *BudgetError, got %v", err)
	}
	if broken.Name != "alpha" || !broken.Directory || broken.Kind != BudgetSkills || !errors.Is(broken, fs.ErrNotExist) {
		t.Fatalf("the error must name the agent and keep the missing target, got %+v", broken)
	}
}
