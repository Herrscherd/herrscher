package core_test

import (
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestCorePurity(t *testing.T) {
	forbidden := []string{
		"github.com/Herrscherd/dctl",
		"github.com/Herrscherd/herrscher-discord-gateway",
		"github.com/Herrscherd/herrscher-claude-backend",
	}
	roots := []string{
		"bridge", "config", "host", "service",
		"internal/control", "internal/forge", "internal/health",
		"internal/instanceid", "internal/manager", "internal/metrics",
		"internal/obs", "internal/state", "internal/supervisor",
		"internal/worktree",
	}
	for _, r := range roots {
		pkg, err := build.ImportDir(filepath.Join(".", r), 0)
		if err != nil {
			t.Fatalf("%s: %v", r, err)
		}
		imports := append(append([]string{}, pkg.Imports...), pkg.TestImports...)
		imports = append(imports, pkg.XTestImports...)
		for _, imp := range imports {
			for _, bad := range forbidden {
				if imp == bad || strings.HasPrefix(imp, bad+"/") {
					t.Errorf("core/%s imports forbidden %q", r, imp)
				}
			}
		}
	}
}

func TestCoreImportsNoPluginModule(t *testing.T) {
	const prefix = "github.com/Herrscherd/herrscher-"
	allowed := []string{
		"github.com/Herrscherd/herrscher-contracts",
		"github.com/Herrscherd/herrscher-transport",
	}
	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		imports, err := pluginImports(fset, path, prefix, allowed)
		if err != nil {
			return err
		}
		for _, imp := range imports {
			t.Errorf("%s imports the plugin module %q: the core knows plugins only through herrscher-contracts", path, imp)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func pluginImports(fset *token.FileSet, path, prefix string, allowed []string) ([]string, error) {
	file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, spec := range file.Imports {
		imp, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(imp, prefix) && !isAllowedModule(imp, allowed) {
			found = append(found, imp)
		}
	}
	return found, nil
}

func isAllowedModule(imp string, allowed []string) bool {
	for _, module := range allowed {
		if imp == module || strings.HasPrefix(imp, module+"/") {
			return true
		}
	}
	return false
}

func TestCoreNamesNoConcretePlatform(t *testing.T) {
	const forbidden = "discord"
	self := "purity_test.go"
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !scannedForPlatform(path, self) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(strings.ToLower(string(data)), forbidden) {
			t.Errorf("%s mentions %q: the core must never name a concrete platform", path, forbidden)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func scannedForPlatform(path, self string) bool {
	if strings.HasSuffix(path, ".json") {
		return filepath.Base(filepath.Dir(path)) == "locales"
	}
	return strings.HasSuffix(path, ".go") && filepath.Base(path) != self
}
