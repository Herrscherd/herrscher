package state

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

func TestEveryPauseReasonSurvivesTheStateFile(t *testing.T) {
	for _, reason := range PauseReasons() {
		data, err := json.Marshal(Session{Name: "s", PausedReason: reason})
		if err != nil {
			t.Fatalf("marshal %v: %v", reason, err)
		}
		var back Session
		if err := json.Unmarshal(data, &back); err != nil {
			t.Fatalf("unmarshal %v: %v", reason, err)
		}
		if back.PausedReason != reason {
			t.Fatalf("round trip of %v = %v", reason, back.PausedReason)
		}
	}
}

func TestEveryPauseReasonHasItsOwnText(t *testing.T) {
	seen := make(map[string]PauseReason)
	for _, reason := range PauseReasons() {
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

func TestPauseReasonsListsEveryDeclaredConstant(t *testing.T) {
	if declared := declaredPauseReasonConstants(t); declared != len(PauseReasons()) {
		t.Fatalf("%d pause reason constants declared, %d listed by PauseReasons", declared, len(PauseReasons()))
	}
}

func declaredPauseReasonConstants(t *testing.T) int {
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
			count += countPauseReasonSpecs(decl)
		}
	}
	return count
}

func countPauseReasonSpecs(decl ast.Decl) int {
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
			typed = isIdentNamed(value.Type, "PauseReason")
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

func TestParsePauseReasonRefusesUnknownText(t *testing.T) {
	if _, err := ParsePauseReason("budget"); err == nil {
		t.Fatal("unknown text parsed as a pause reason")
	}
	if reason, err := ParsePauseReason(""); err != nil || reason != 0 {
		t.Fatalf("empty text = %v, %v; want the zero reason", reason, err)
	}
}
