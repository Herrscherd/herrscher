package pause

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

func TestEveryReasonHasItsOwnText(t *testing.T) {
	seen := make(map[string]Reason)
	for _, reason := range Reasons() {
		text := reason.String()
		if text == "" || strings.HasPrefix(text, "pause(") {
			t.Fatalf("%d has no text of its own: %q", reason, text)
		}
		if other, dup := seen[text]; dup {
			t.Fatalf("%q is the text of both %d and %d", text, other, reason)
		}
		seen[text] = reason
	}
}

func TestReasonsListsEveryDeclaredConstant(t *testing.T) {
	if declared := declaredReasonConstants(t); declared != len(Reasons()) {
		t.Fatalf("%d pause reason constants declared, %d listed by Reasons", declared, len(Reasons()))
	}
}

func declaredReasonConstants(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package: %v", err)
	}
	files := token.NewFileSet()
	count := 0
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(files, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range file.Decls {
			count += countReasonSpecs(decl)
		}
	}
	return count
}

func countReasonSpecs(decl ast.Decl) int {
	gen, ok := decl.(*ast.GenDecl)
	if !ok || gen.Tok != token.CONST {
		return 0
	}
	count := 0
	typed := false
	for _, spec := range gen.Specs {
		value, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		if value.Type != nil {
			typed = isIdentNamed(value.Type, "Reason")
		} else if len(value.Values) > 0 {
			typed = false
		}
		if typed {
			count += len(value.Names)
		}
	}
	return count
}

func isIdentNamed(expr ast.Expr, name string) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && ident.Name == name
}

func TestParseRefusesUnknownText(t *testing.T) {
	if _, err := Parse("budget"); err == nil {
		t.Fatal("unknown text parsed as a pause reason")
	}
	if reason, err := Parse(""); err != nil || reason != 0 {
		t.Fatalf("empty text = %v, %v; want the zero reason", reason, err)
	}
}
