package host

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const stateSources = "../internal/state"

func TestEveryExportedStateSentinelHasItsTranslation(t *testing.T) {
	exported := exportedStateSentinels(t)
	translated := tableSentinelNames(t)
	for _, name := range exported {
		if !slices.Contains(translated, name) {
			t.Errorf("state.%s is exported but has no row in stateFaults (core/host/state_faults.go)", name)
		}
	}
	for _, name := range translated {
		if !slices.Contains(exported, name) {
			t.Errorf("stateFaults row state.%s names no exported sentinel of the state package", name)
		}
	}
}

func TestEveryStateFaultRendersInFrench(t *testing.T) {
	for _, fault := range stateFaults() {
		out := localizeHostError(clitext.NewMessages(), clitext.NewMessages(), i18n.French, fault.sentinel)
		if _, localized := errors.AsType[localizedHostError](out); !localized || out.Error() == fault.sentinel.Error() {
			t.Errorf("%v reaches the operator without its French text: %q", fault.sentinel, out.Error())
		}
	}
}

func exportedStateSentinels(t *testing.T) []string {
	t.Helper()
	var names []string
	for _, path := range stateSourceFiles(t) {
		names = append(names, sentinelNamesIn(t, path)...)
	}
	return names
}

func stateSourceFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(stateSources, "*.go"))
	if err != nil {
		t.Fatalf("listing the state package: %v", err)
	}
	var sources []string
	for _, path := range files {
		if !strings.HasSuffix(path, "_test.go") {
			sources = append(sources, path)
		}
	}
	return sources
}

func sentinelNamesIn(t *testing.T, path string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	var names []string
	for _, decl := range file.Decls {
		if gen, isGen := decl.(*ast.GenDecl); isGen && gen.Tok == token.VAR {
			names = append(names, stateErrSpecNames(gen)...)
		}
	}
	return names
}

func stateErrSpecNames(gen *ast.GenDecl) []string {
	var names []string
	for _, spec := range gen.Specs {
		valueSpec, isValue := spec.(*ast.ValueSpec)
		if !isValue {
			continue
		}
		for _, name := range valueSpec.Names {
			if strings.HasPrefix(name.Name, "Err") && ast.IsExported(name.Name) {
				names = append(names, name.Name)
			}
		}
	}
	return names
}

func tableSentinelNames(t *testing.T) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "state_faults.go", nil, 0)
	if err != nil {
		t.Fatalf("parsing state_faults.go: %v", err)
	}
	var names []string
	ast.Inspect(file, func(node ast.Node) bool {
		row, isRow := node.(*ast.CompositeLit)
		if !isRow || len(row.Elts) != 2 {
			return true
		}
		if selector, isSelector := row.Elts[0].(*ast.SelectorExpr); isSelector {
			names = append(names, selector.Sel.Name)
		}
		return true
	})
	return names
}
