package worktree

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeFiles(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(root, name), []byte("12345"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDiskUsageSumsFilesAndStopsAtTheEntryCap(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, "a", "b", "c")

	full, err := DiskUsage(t.Context(), root, DefaultUsageEntries, NewEntryBudget(TotalUsageEntries))
	if err != nil {
		t.Fatal(err)
	}
	if full.Bytes != 15 || !full.Complete {
		t.Fatalf("full = %+v", full)
	}
	capped, err := DiskUsage(t.Context(), root, 2, NewEntryBudget(TotalUsageEntries))
	if err != nil {
		t.Fatal(err)
	}
	if capped.Complete {
		t.Fatalf("capped walk reports a complete size: %+v", capped)
	}
}

func TestDiskUsageSharesOneBudgetAcrossWalks(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	writeFiles(t, first, "a", "b", "c")
	writeFiles(t, second, "a", "b", "c")
	budget := NewEntryBudget(5)

	complete, err := DiskUsage(t.Context(), first, DefaultUsageEntries, budget)
	if err != nil {
		t.Fatal(err)
	}
	if !complete.Complete {
		t.Fatalf("first walk within the budget reports an incomplete size: %+v", complete)
	}
	spent, err := DiskUsage(t.Context(), second, DefaultUsageEntries, budget)
	if err != nil {
		t.Fatal(err)
	}
	if spent.Complete {
		t.Fatalf("second walk past the shared budget reports a complete size: %+v", spent)
	}
}

func TestDiskUsageStopsWithTheContext(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, "a")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := DiskUsage(ctx, root, DefaultUsageEntries, NewEntryBudget(TotalUsageEntries)); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestDiskUsageReportsAnErrorForAMissingRoot(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")

	if _, err := DiskUsage(t.Context(), missing, DefaultUsageEntries, NewEntryBudget(TotalUsageEntries)); err == nil {
		t.Fatal("DiskUsage of a missing root returned no error")
	}
}

func TestDiskUsageReportsAnErrorForAnUnreadableRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every directory, so a root directory cannot be made unreadable")
	}
	root := t.TempDir()
	writeFiles(t, root, "a")
	if err := os.Chmod(root, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(root, 0o700); err != nil {
			t.Error(err)
		}
	})

	if _, err := DiskUsage(t.Context(), root, DefaultUsageEntries, NewEntryBudget(TotalUsageEntries)); err == nil {
		t.Fatal("DiskUsage of an unreadable root returned no error")
	}
}
