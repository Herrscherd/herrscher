package msgcat

import (
	"go/ast"
	"go/parser"
	"go/token"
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
		checkCatalogSource(t, path)
		return nil
	})
	if err != nil {
		t.Fatalf("walking the repository: %v", err)
	}
}

func skippedDirectory(name string) bool {
	return name == ".git" || name == "node_modules" || name == "testdata"
}

func isCatalogSource(path string) bool {
	return strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") && filepath.Dir(path) != filepath.Join(repositoryRoot, "core", "msgcat")
}

func TestCatalogCheckRefusesAnEmbeddedCatalogueOutsideMsgcat(t *testing.T) {
	for _, dirName := range []string{"locales", "dictionary"} {
		dir := t.TempDir()
		writeCatalogue(t, filepath.Join(dir, dirName))
		path := filepath.Join(dir, "strings.go")
		writeSource(t, path, "package strings\n\nimport \"embed\"\n\n// msgcat.Sub(messages) is not a call\n//go:embed "+dirName+"\nvar messages embed.FS\n")
		problems, err := catalogProblems(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(problems) != 1 {
			t.Fatalf("embedding %s outside msgcat: problems %v, want one", dirName, problems)
		}
	}
}

func TestCatalogCheckRefusesAnEmbedInsideAVarBlockOutsideMsgcat(t *testing.T) {
	dir := t.TempDir()
	writeCatalogue(t, filepath.Join(dir, "dictionary"))
	path := filepath.Join(dir, "strings.go")
	writeSource(t, path, "package strings\n\nimport \"embed\"\n\nvar (\n\t//go:embed dictionary\n\tmessages embed.FS\n)\n")
	problems, err := catalogProblems(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 {
		t.Fatalf("an embed on a spec of a var block outside msgcat: problems %v, want one", problems)
	}
}

func TestCatalogSourceExcludesOnlyTheMsgcatDirectory(t *testing.T) {
	msgcatSource := filepath.Join(repositoryRoot, "core", "msgcat", "catalog.go")
	if isCatalogSource(msgcatSource) {
		t.Fatalf("%s is the msgcat package itself, it must not be checked", msgcatSource)
	}
	sibling := filepath.Join(repositoryRoot, "core", "msgcatfoo", "strings.go")
	if !isCatalogSource(sibling) {
		t.Fatalf("%s is not msgcat, it must be checked", sibling)
	}
}

func TestCatalogCheckAcceptsAnEmbeddedCatalogueThroughMsgcat(t *testing.T) {
	dir := t.TempDir()
	writeCatalogue(t, filepath.Join(dir, "dictionary"))
	path := filepath.Join(dir, "strings.go")
	writeSource(t, path, "package strings\n\nimport \"embed\"\n\n//go:embed dictionary\nvar messages embed.FS\n\nvar _ = msgcat.Sub(messages)\n")
	problems, err := catalogProblems(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("a catalogue read through msgcat: problems %v, want none", problems)
	}
}

func writeCatalogue(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "en.json"), []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeSource(t *testing.T, path, src string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
}

func checkCatalogSource(t *testing.T, path string) {
	t.Helper()
	problems, err := catalogProblems(path)
	if err != nil {
		t.Errorf("%s: %v", path, err)
	}
	for _, problem := range problems {
		t.Error(problem)
	}
}

func catalogProblems(path string) ([]string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	var problems []string
	if callsSelector(file, "i18n", "NewCatalog") {
		problems = append(problems, path+" builds a catalogue directly, use msgcat")
	}
	return append(problems, unownedEmbeds(path, file)...), nil
}

func unownedEmbeds(path string, file *ast.File) []string {
	passedToMsgcat := identsPassedToMsgcat(file)
	var problems []string
	for _, decl := range file.Decls {
		general, isGen := decl.(*ast.GenDecl)
		if !isGen {
			continue
		}
		for _, spec := range general.Specs {
			value, isValue := spec.(*ast.ValueSpec)
			if !isValue {
				continue
			}
			patterns := embedPatterns(general.Doc, value.Doc)
			if len(patterns) == 0 || !holdsCatalogues(filepath.Dir(path), patterns) {
				continue
			}
			problems = append(problems, unownedNames(path, value, passedToMsgcat)...)
		}
	}
	return problems
}

func unownedNames(path string, value *ast.ValueSpec, passedToMsgcat map[string]bool) []string {
	var problems []string
	for _, name := range value.Names {
		if !passedToMsgcat[name.Name] {
			problems = append(problems, path+" embeds catalogues through "+name.Name+" without msgcat")
		}
	}
	return problems
}

func embedPatterns(docs ...*ast.CommentGroup) []string {
	var patterns []string
	for _, doc := range docs {
		if doc == nil {
			continue
		}
		for _, comment := range doc.List {
			directive, found := strings.CutPrefix(comment.Text, "//go:embed")
			if found {
				patterns = append(patterns, strings.Fields(directive)...)
			}
		}
	}
	return patterns
}

func holdsCatalogues(dir string, patterns []string) bool {
	for _, pattern := range patterns {
		target := filepath.Join(dir, pattern)
		if info, err := os.Stat(target); err == nil && info.IsDir() {
			if _, err := os.Stat(filepath.Join(target, "en.json")); err == nil {
				return true
			}
		}
		if filepath.Base(target) == "en.json" {
			return true
		}
	}
	return false
}

func identsPassedToMsgcat(file *ast.File) map[string]bool {
	passed := make(map[string]bool)
	ast.Inspect(file, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall || !isSelectorOn(call.Fun, "msgcat") {
			return true
		}
		for _, arg := range call.Args {
			if ident, isIdent := arg.(*ast.Ident); isIdent {
				passed[ident.Name] = true
			}
		}
		return true
	})
	return passed
}

func callsSelector(file *ast.File, pkg, name string) bool {
	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall {
			return true
		}
		if selector, isSelector := call.Fun.(*ast.SelectorExpr); isSelector && selector.Sel.Name == name && isSelectorOn(selector, pkg) {
			found = true
		}
		return !found
	})
	return found
}

func isSelectorOn(expr ast.Expr, pkg string) bool {
	selector, isSelector := expr.(*ast.SelectorExpr)
	if !isSelector {
		return false
	}
	ident, isIdent := selector.X.(*ast.Ident)
	return isIdent && ident.Name == pkg
}
