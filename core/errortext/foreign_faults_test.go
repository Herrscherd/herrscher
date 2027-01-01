package errortext

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type faultSource struct {
	pkg     string
	pattern string
}

func faultSources() []faultSource {
	return []faultSource{
		{pkg: "state", pattern: "../internal/state/*.go"},
		{pkg: "mcp", pattern: "../internal/mcp/record.go"},
		{pkg: "connection", pattern: "../internal/connection/*.go"},
		{pkg: "forge", pattern: "../internal/forge/agent_review.go"},
		{pkg: "forge", pattern: "../internal/forge/pull_request.go"},
		{pkg: "organisation", pattern: "../internal/organisation/errors.go"},
		{pkg: "projects", pattern: "../internal/projects/errors.go"},
		{pkg: "authz", pattern: "../internal/authz/actor.go"},
		{pkg: "skilllibrary", pattern: "../internal/skilllibrary/activation.go"},
		{pkg: "filelock", pattern: "../../internal/filelock/*.go"},
	}
}

func TestEveryExportedStoreSentinelHasItsTranslation(t *testing.T) {
	exported := exportedSentinels(t)
	translated := tableSentinelNames(t)
	for _, name := range exported {
		if !slices.Contains(translated, name) {
			t.Errorf("%s is exported but has no row in foreignFaults (core/errortext/foreign_faults.go), nor a key of its own", name)
		}
	}
	for _, name := range translated {
		if scanned(name) && !slices.Contains(exported, name) {
			t.Errorf("foreignFaults row %s names no exported sentinel of its package", name)
		}
	}
}

func scanned(sentinel string) bool {
	return slices.ContainsFunc(faultSources(), func(source faultSource) bool {
		return strings.HasPrefix(sentinel, source.pkg+".")
	})
}

func TestEveryForeignFaultRendersInFrench(t *testing.T) {
	for _, fault := range foreignFaults() {
		out := Localize(clitext.NewMessages(), i18n.French, fault.sentinel)
		if _, localized := errors.AsType[cli.PhrasedError](out); !localized || out.Error() == fault.sentinel.Error() {
			t.Errorf("%v reaches the operator without its French text: %q", fault.sentinel, out.Error())
		}
	}
}

func exportedSentinels(t *testing.T) []string {
	t.Helper()
	var names []string
	for _, source := range faultSources() {
		for _, path := range sourceFilesMatching(t, source.pattern) {
			for _, name := range sentinelNamesIn(t, path) {
				names = append(names, source.pkg+"."+name)
			}
		}
	}
	return names
}

func sourceFilesMatching(t *testing.T, pattern string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.FromSlash(pattern))
	if err != nil {
		t.Fatalf("listing %s: %v", pattern, err)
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
		if !isValue || carriesItsTranslation(valueSpec) {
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

func carriesItsTranslation(spec *ast.ValueSpec) bool {
	if len(spec.Values) == 0 {
		return false
	}
	call, isCall := spec.Values[0].(*ast.CallExpr)
	return isCall && types.ExprString(call.Fun) == "localized.NewSentinel"
}

func tableSentinelNames(t *testing.T) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "foreign_faults.go", nil, 0)
	if err != nil {
		t.Fatalf("parsing foreign_faults.go: %v", err)
	}
	var names []string
	ast.Inspect(file, func(node ast.Node) bool {
		row, isRow := node.(*ast.CompositeLit)
		if !isRow || len(row.Elts) != 2 {
			return true
		}
		if selector, isSelector := row.Elts[0].(*ast.SelectorExpr); isSelector {
			names = append(names, types.ExprString(selector))
		}
		return true
	})
	return names
}
