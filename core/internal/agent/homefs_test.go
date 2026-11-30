package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type parentCase struct {
	name   string
	parent string
	run    func(context.Context, Agent, string) error
}

func symlinkedParentCases() []parentCase {
	materialize := func(ctx context.Context, a Agent, wt string) error {
		return a.MaterializeAs(ctx, wt, "herrscher-test")
	}
	hook := func(ctx context.Context, _ Agent, wt string) error {
		return MaterializeHook(ctx, wt, "herrscher-test")
	}
	return []parentCase{
		{"claude dir", ".claude", materialize},
		{"codex dir", ".codex", materialize},
		{"grok dir", ".grok", materialize},
		{"grok hooks dir", filepath.Join(".grok", "hooks"), materialize},
		{"claude dir through the hook", ".claude", hook},
	}
}

func TestMaterializeRefusesSymlinkedParents(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symbolic links needs privileges on Windows")
	}
	for _, tc := range symlinkedParentCases() {
		t.Run(tc.name, func(t *testing.T) {
			outside, err := materializeOverSymlinkedParent(t, tc.parent, tc.run)
			if _, ok := errors.AsType[*SymlinkedFileError](err); !ok {
				t.Fatalf("want a SymlinkedFileError for the symlinked %s, got %v", tc.parent, err)
			}
			requireNothingWritten(t, outside)
		})
	}
}

func TestMaterializeRefusesInRootSymlinkedParents(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symbolic links needs privileges on Windows")
	}
	for _, tc := range symlinkedParentCases() {
		t.Run(tc.name, func(t *testing.T) {
			inside, err := materializeOverInRootParent(t, tc.parent, tc.run)
			if _, ok := errors.AsType[*SymlinkedFileError](err); !ok {
				t.Fatalf("want a SymlinkedFileError for the in-home symlink %s, got %v", tc.parent, err)
			}
			requireNothingWritten(t, inside)
		})
	}
}

func TestMaterializeRefusesSymlinkedParentsWhenTheHomeIsStaged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symbolic links needs privileges on Windows")
	}
	a := profiledAgent(t, `{"worker": ["alpha"]}`)
	a.Role = RoleWorker
	writeAgentFile(t, a, userFile, "USER NOTES")
	dst := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dst, ".codex")); err != nil {
		t.Fatal(err)
	}
	err := a.MaterializeIntoAs(dst, "/work/tree", "herrscher-test")
	if _, ok := errors.AsType[*SymlinkedFileError](err); !ok {
		t.Fatalf("want a SymlinkedFileError for the staged .codex, got %v", err)
	}
	requireNothingWritten(t, outside)
}

func materializeOverSymlinkedParent(t *testing.T, parent string, run func(context.Context, Agent, string) error) (string, error) {
	t.Helper()
	a := profiledAgent(t, `{"worker": ["alpha"]}`)
	a.Role = RoleWorker
	writeAgentFile(t, a, userFile, "USER NOTES")
	wt := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(wt, parent)
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	return outside, run(t.Context(), a, wt)
}

func materializeOverInRootParent(t *testing.T, parent string, run func(context.Context, Agent, string) error) (string, error) {
	t.Helper()
	a := profiledAgent(t, `{"worker": ["alpha"]}`)
	a.Role = RoleWorker
	writeAgentFile(t, a, userFile, "USER NOTES")
	wt := t.TempDir()
	link := filepath.Join(wt, parent)
	inside := filepath.Join(wt, "inside", parent)
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	target, err := filepath.Rel(filepath.Dir(link), inside)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	return inside, run(t.Context(), a, wt)
}

func requireNothingWritten(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("files were written through the symlinked parent into %s: %d entries", dir, len(entries))
	}
}
