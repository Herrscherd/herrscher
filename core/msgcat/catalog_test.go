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

func TestOnlyMsgcatBuildsCatalogsAndEmbedsLocales(t *testing.T) {
	err := filepath.WalkDir(repositoryRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && skippedDirectory(entry.Name()) {
			return filepath.SkipDir
		}
		if entry.IsDir() || !isCatalogSource(path) {
			return nil
		}
		return checkCatalogSource(t, path)
	})
	if err != nil {
		t.Fatalf("walking the repository: %v", err)
	}
}

func skippedDirectory(name string) bool {
	return name == ".git" || name == "node_modules" || name == "testdata"
}

func isCatalogSource(path string) bool {
	return strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") && !strings.HasPrefix(path, filepath.Join(repositoryRoot, "core", "msgcat"))
}

func checkCatalogSource(t *testing.T, path string) error {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if strings.Contains(string(src), "i18n.NewCatalog(") {
		t.Errorf("%s builds a catalogue directly, use msgcat", path)
	}
	if strings.Contains(string(src), "go:embed locales") && !strings.Contains(string(src), "msgcat.") {
		t.Errorf("%s embeds the locales without msgcat", path)
	}
	return nil
}
