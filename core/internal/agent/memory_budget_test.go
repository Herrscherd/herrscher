package agent

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeMemoryBudget(t *testing.T, root, name, content string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, memoryBudgetFile), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMemoryBudgetAbsentAgentDirectoryMeansOff(t *testing.T) {
	got, err := NewStore(t.TempDir()).MemoryBudget("alpha")
	if err != nil || got != (MemoryBudget{}) {
		t.Fatalf("an agent without a directory must have no budget, got %+v, %v", got, err)
	}
}

func TestMemoryBudgetAbsentFileMeansOff(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "alpha"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := NewStore(root).MemoryBudget("alpha")
	if err != nil || got != (MemoryBudget{}) {
		t.Fatalf("an agent without the file must have no budget, got %+v, %v", got, err)
	}
}

func TestMemoryBudgetReadsTheRecallCap(t *testing.T) {
	root := t.TempDir()
	writeMemoryBudget(t, root, "alpha", `{"recallTokens": 500}`)
	got, err := NewStore(root).MemoryBudget("alpha")
	if err != nil {
		t.Fatalf("MemoryBudget: %v", err)
	}
	if got != (MemoryBudget{RecallTokens: 500}) {
		t.Fatalf("budget = %+v", got)
	}
}

func TestMemoryBudgetRefusesAnUnreadableFile(t *testing.T) {
	cases := []struct {
		name    string
		content string
	}{
		{name: "unknown field", content: `{"recallTokens": 500, "menuTokens": 3}`},
		{name: "trailing data", content: `{"recallTokens": 500} {}`},
		{name: "negative cap", content: `{"recallTokens": -1}`},
		{name: "not json", content: `recallTokens: 500`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeMemoryBudget(t, root, "alpha", tc.content)
			_, err := NewStore(root).MemoryBudget("alpha")
			if _, ok := errors.AsType[*BudgetError](err); !ok {
				t.Fatalf("%s must be refused with a *BudgetError, got %v", tc.name, err)
			}
		})
	}
}

func TestMemoryBudgetDanglingDirectoryLinkIsADirectoryError(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(filepath.Join(root, "missing"), filepath.Join(root, "alpha")); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	_, err := NewStore(root).MemoryBudget("alpha")
	broken, ok := errors.AsType[*BudgetError](err)
	if !ok || !broken.Directory || broken.Name != "alpha" || broken.Kind != BudgetMemory {
		t.Fatalf("a dangling agent directory must be a memory directory error naming the agent, got %v", err)
	}
}
