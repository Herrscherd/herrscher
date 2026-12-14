package msgcat

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const repositoryRoot = "../.."

func TestEveryLocalesDirectoryLoads(t *testing.T) {
	dirs := localesDirectories(t)
	if len(dirs) == 0 {
		t.Fatal("no locales directory found")
	}
	for _, dir := range dirs {
		parent := filepath.Dir(dir)
		if _, err := Load(nil, os.DirFS(parent)); err != nil {
			t.Errorf("%s does not load: %v", dir, err)
		}
	}
}

func TestEveryLocalesDirectoryHasEnglishAndFrench(t *testing.T) {
	for _, dir := range localesDirectories(t) {
		for _, file := range []string{"en.json", "fr.json"} {
			if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
				t.Errorf("%s: %v", dir, err)
			}
		}
	}
}

func localesDirectories(t *testing.T) []string {
	t.Helper()
	var dirs []string
	err := filepath.WalkDir(repositoryRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && (entry.Name() == ".git" || entry.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if entry.IsDir() && entry.Name() == Dir && !strings.Contains(path, "testdata") {
			dirs = append(dirs, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the repository: %v", err)
	}
	return dirs
}
