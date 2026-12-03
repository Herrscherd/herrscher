package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestKeyedSentinelAcceptsOnlyCatalogReferences(t *testing.T) {
	t.Parallel()
	source := "package manage\n\nvar errWrapped = keyed{errKnown, clitext.CommandUnknown}\nvar errOther = keyed{errLocal, other.Name}\n"
	file, err := parser.ParseFile(token.NewFileSet(), "sentinels.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	translated := keyedSentinelNames([]*ast.File{file})
	if !translated["errKnown"] {
		t.Fatal("a sentinel keyed by a clitext reference is not treated as translated")
	}
	if translated["errLocal"] {
		t.Fatal("a sentinel keyed by a foreign selector is treated as translated")
	}
}

func TestMissingScopeDirectoryIsAnError(t *testing.T) {
	t.Parallel()
	if _, err := collect(t.TempDir(), []string{"manage"}); err == nil {
		t.Fatal("a missing directory of the scope was read as if it were empty")
	}
}
