package agent

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func stagedTemplateDirs() []string {
	return []string{".claude", ".grok", ".grok/hooks", ".herrscher", ".herrscher/tmp"}
}

func stagedTemplateFiles() []string {
	return []string{
		".claude/CLAUDE.md",
		".claude/settings.json",
		".grok/hooks/herrscher-approve.json",
		".herrscher/mcp-footprint.json",
		"AGENTS.md",
	}
}

type stagedEntry struct {
	dir  bool
	size int64
}

func snapshotTree(t *testing.T, root string) map[string]stagedEntry {
	t.Helper()
	tree := make(map[string]stagedEntry)
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		tree[filepath.ToSlash(rel)] = stagedEntry{dir: info.IsDir(), size: info.Size()}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func TestStageAgentLeavesOnlyTheTemplateInAnEmptyStagingDirectory(t *testing.T) {
	a := profiledAgent(t, "")
	dst := t.TempDir()
	before, err := os.Lstat(dst)
	if err != nil {
		t.Fatal(err)
	}

	files, err := a.StageAgent(dst, t.TempDir(), "/bin/herrscher")
	if err != nil {
		t.Fatal(err)
	}

	after, err := os.Lstat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) {
		t.Fatal("the staging directory was replaced during StageAgent")
	}
	tree := snapshotTree(t, dst)
	assertStagedTemplateTree(t, tree)
	assertProviderFilesStayInMemory(t, files, tree)
}

func assertStagedTemplateTree(t *testing.T, tree map[string]stagedEntry) {
	t.Helper()
	want := append(stagedTemplateDirs(), stagedTemplateFiles()...)
	slices.Sort(want)
	if got := slices.Sorted(maps.Keys(tree)); !slices.Equal(got, want) {
		t.Fatalf("the staging directory holds %v after StageAgent, want exactly the template %v", got, want)
	}
	for _, dir := range stagedTemplateDirs() {
		if !tree[dir].dir {
			t.Fatalf("%s is not a directory in the staging directory", dir)
		}
	}
	for _, rel := range stagedTemplateFiles() {
		if tree[rel].dir || tree[rel].size == 0 {
			t.Fatalf("the template file %s is missing or empty", rel)
		}
	}
}

func assertProviderFilesStayInMemory(t *testing.T, files map[string][]byte, tree map[string]stagedEntry) {
	t.Helper()
	for _, rel := range providerRels() {
		if _, inMemory := files[rel]; !inMemory {
			t.Fatalf("StageAgent returned no in-memory content for %s", rel)
		}
		if _, onDisk := tree[rel]; onDisk {
			t.Fatalf("StageAgent wrote the provider file %s into the staging directory", rel)
		}
	}
}
