package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"unicode"
)

const (
	houseModules      = "github.com/Herrscherd/"
	hostModule        = houseModules + "herrscher"
	contractsModule   = houseModules + "herrscher-contracts"
	transportModule   = houseModules + "herrscher-transport"
	pluginPackages    = hostModule + "/plugins/"
	pluginDir         = "plugins/"
	pluginImportsFile = "plugins.go"
	localesDir        = "locales"
	shortWordLength   = 4
)

const setupLotExemption = "manage/ core/clitext/keys_setup.go cli.setup."

type exemption struct {
	path   string
	text   string
	reason string
}

func (e exemption) String() string {
	return strings.TrimSpace(e.path + " " + e.text)
}

func exemptPaths() []exemption {
	return []exemption{
		{path: "purity_test.go", reason: "it lists the forbidden words"},
		{path: "e2e/", reason: "it runs the real plugins against stand-ins for the command lines they call by name"},
	}
}

func exemptIdentifiers() []exemption {
	const cloneError = "an Err prefix followed by Clone, which spells the name of a plugin"
	return []exemption{
		{text: "ErrCloneUnsupported", reason: cloneError},
		{text: "HostErrCloneUnsupported", reason: cloneError},
		{text: "HostErrCloneFailed", reason: cloneError},
	}
}

func exemptTexts() []exemption {
	const toolchain = "the address of a Go module that a build tool downloads"
	return []exemption{
		{path: "core/usage/prices_source.go", text: "https://raw.githubusercontent.com/", reason: "the public address of the price list"},
		{path: "core/host/remote_e2e_account_test.go", text: "GITHUB_ACTIONS", reason: "the variable the continuous integration sets"},
		{path: "scripts/check.sh", text: "github.com/golangci/", reason: toolchain},
		{path: "scripts/check_only_test.sh", text: ".github/workflows", reason: "the folder of the continuous integration"},
		{path: "scripts/install.sh", text: "go install github.com/", reason: toolchain},
	}
}

func vendorWords() []string {
	return []string{
		"agy", "anthropic", "chatgpt", "copilot", "dctl", "fable", "gemini", "gitlab", "glab", "gmail", "google",
		"gpt", "haiku", "notion", "openai", "openrouter", "opus", "slack", "sonnet", "typesafe", "xai",
	}
}

func genericPluginNames() []string {
	return []string{"cursor", "llm", "mail", "orchestrator"}
}

const boundMention = `\bmail(_|box)|\bmail-mcp|(?-i:Cursor|cursor|[Mm]ail|LLM|llm)(?-i:Backend|Account|Broker|Instance|Connector|Extractor)s?\b`

func pluginNamesRefusedAlone() []string {
	return []string{"cursor", "llm", "mail"}
}

type piece struct {
	line int
	text string
}

type purityScan struct {
	root      fs.FS
	modules   []string
	words     []string
	qualified *regexp.Regexp
	used      map[string]bool
	faults    []string
}

func newPurityScan(root fs.FS) (*purityScan, error) {
	imports, err := importsOf(root, pluginImportsFile)
	if err != nil {
		return nil, err
	}
	scan := &purityScan{root: root, used: make(map[string]bool)}
	var bases []string
	for _, imported := range imports {
		if strings.HasPrefix(imported, pluginPackages) {
			continue
		}
		scan.modules = append(scan.modules, imported)
		base := path.Base(imported)
		bases = append(bases, regexp.QuoteMeta(base))
		scan.addPluginName(base)
	}
	scan.words = append(scan.words, vendorWords()...)
	scan.qualified = regexp.MustCompile(`(?i)\b(` + strings.Join(bases, "|") + `)\b|\.cursor[/"]|cursor[-_](agent|api|cmd)|` + boundMention)
	return scan, nil
}

func (s *purityScan) addPluginName(module string) {
	name, _, _ := strings.Cut(strings.TrimPrefix(module, "herrscher-"), "-")
	if slices.Contains(genericPluginNames(), name) {
		s.used[name] = true
		return
	}
	s.words = append(s.words, name)
}

func importsOf(root fs.FS, name string) ([]string, error) {
	source, err := fs.ReadFile(root, name)
	if err != nil {
		return nil, err
	}
	file, err := parser.ParseFile(token.NewFileSet(), name, source, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	imports := make([]string, 0, len(file.Imports))
	for _, spec := range file.Imports {
		imported, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		imports = append(imports, imported)
	}
	return imports, nil
}

func (s *purityScan) run() error {
	return fs.WalkDir(s.root, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name != "." && strings.HasPrefix(entry.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if name == pluginImportsFile {
			return nil
		}
		return s.file(name)
	})
}

func (s *purityScan) file(name string) error {
	if !strings.HasPrefix(name, "docs/") {
		s.judge(name, piece{text: name})
	}
	if path.Ext(name) == ".go" {
		return s.goFile(name)
	}
	if path.Ext(name) == ".json" && path.Base(path.Dir(name)) == localesDir {
		return s.catalogue(name)
	}
	if !slices.Contains([]string{".json", ".txtar", ".sh", ".example"}, path.Ext(name)) {
		return nil
	}
	source, err := fs.ReadFile(s.root, name)
	if err != nil {
		return err
	}
	for index, line := range strings.Split(string(source), "\n") {
		s.judge(name, piece{line: index + 1, text: line})
	}
	return nil
}

func (s *purityScan) goFile(name string) error {
	imports, err := importsOf(s.root, name)
	if err != nil {
		return err
	}
	for _, imported := range imports {
		if s.forbiddenImport(name, imported) {
			s.faults = append(s.faults, fmt.Sprintf("%s imports the plugin module %q: only %s may", name, imported, pluginImportsFile))
		}
	}
	source, err := fs.ReadFile(s.root, name)
	if err != nil || s.cannotMention(source) {
		return err
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, source, parser.ParseComments)
	if err != nil {
		return err
	}
	judge := func(pos token.Pos, text string) { s.judge(name, piece{line: fset.Position(pos).Line, text: text}) }
	for _, group := range file.Comments {
		for _, comment := range group.List {
			judge(comment.Pos(), comment.Text)
		}
	}
	ast.Inspect(file, func(node ast.Node) bool { return judgeNode(node, judge) })
	return nil
}

func judgeNode(node ast.Node, judge func(token.Pos, string)) bool {
	switch node := node.(type) {
	case *ast.ImportSpec:
		if node.Name != nil {
			judge(node.Pos(), node.Name.Name)
		}
		return false
	case *ast.Ident:
		judge(node.Pos(), node.Name)
	case *ast.BasicLit:
		if node.Kind == token.STRING {
			judge(node.Pos(), node.Value)
		}
	}
	return true
}

func (s *purityScan) cannotMention(source []byte) bool {
	lowered := strings.ToLower(string(source))
	return !slices.ContainsFunc(pluginNamesRefusedAlone(), func(name string) bool { return strings.Contains(lowered, name) }) && !s.qualified.Match(source) &&
		!slices.ContainsFunc(s.words, func(word string) bool { return strings.Contains(lowered, word) })
}

func (s *purityScan) forbiddenImport(name, imported string) bool {
	if strings.HasPrefix(imported, pluginPackages) {
		return !strings.HasPrefix(name, pluginDir)
	}
	if slices.ContainsFunc(s.modules, func(module string) bool { return within(module, imported) }) {
		return true
	}
	if !strings.HasPrefix(imported, houseModules) {
		return false
	}
	return !slices.ContainsFunc([]string{hostModule, contractsModule, transportModule}, func(module string) bool { return within(module, imported) })
}

func within(module, imported string) bool {
	return imported == module || strings.HasPrefix(imported, module+"/")
}

func (s *purityScan) catalogue(name string) error {
	source, err := fs.ReadFile(s.root, name)
	if err != nil {
		return err
	}
	var entries []map[string]any
	if err := json.Unmarshal(source, &entries); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	lines := make(map[string]int)
	for index, line := range strings.Split(string(source), "\n") {
		if _, key, found := strings.Cut(line, `"id": "`); found {
			lines[strings.TrimRight(key, "\",")] = index + 1
		}
	}
	for _, entry := range entries {
		key := fmt.Sprint(entry["id"])
		for _, value := range entry {
			if text := fmt.Sprint(value); !s.setupKey(key, text) {
				s.judge(name, piece{line: lines[key], text: text})
			}
		}
	}
	return nil
}

func (s *purityScan) setupKey(key, text string) bool {
	for _, prefix := range strings.Fields(setupLotExemption) {
		if strings.HasPrefix(key, prefix) {
			s.spend(prefix, text)
			return true
		}
	}
	return false
}

func (s *purityScan) spend(exempted, text string) {
	if s.mention(text) != "" {
		s.used[exempted] = true
	}
}

func (s *purityScan) judge(name string, found piece) {
	if s.mention(found.text) == "" || s.exemptFile(name) {
		return
	}
	if word := s.mention(s.withoutExemptions(name, found.text)); word != "" {
		s.faults = append(s.faults, fmt.Sprintf("%s:%d names %q in %s", name, found.line, word, strings.TrimSpace(found.text)))
	}
}

func (s *purityScan) exemptFile(name string) bool {
	paths := strings.Fields(setupLotExemption)
	for _, exempted := range exemptPaths() {
		paths = append(paths, exempted.path)
	}
	for _, exempted := range paths {
		if name == exempted || strings.HasSuffix(exempted, "/") && strings.HasPrefix(name, exempted) {
			s.used[exempted] = true
			return true
		}
	}
	return false
}

func (s *purityScan) withoutExemptions(name, text string) string {
	for _, exempted := range exemptIdentifiers() {
		whole := regexp.MustCompile(`\b` + exempted.text + `\b`)
		if whole.MatchString(text) {
			s.used[exempted.String()] = true
			text = whole.ReplaceAllString(text, "")
		}
	}
	for _, exempted := range exemptTexts() {
		if name == exempted.path && strings.Contains(text, exempted.text) {
			s.used[exempted.String()] = true
			text = strings.ReplaceAll(text, exempted.text, "")
		}
	}
	return text
}

func (s *purityScan) mention(text string) string {
	text = strings.ReplaceAll(text, houseModules, "")
	if found := s.qualified.FindString(text); found != "" {
		return found
	}
	if value, err := strconv.Unquote(text); err == nil && slices.Contains(pluginNamesRefusedAlone(), strings.ToLower(value)) {
		return value
	}
	lowered := strings.ToLower(text)
	tokens := wordsOf(text)
	for _, word := range s.words {
		if len(word) > shortWordLength && strings.Contains(lowered, word) || slices.Contains(tokens, word) {
			return word
		}
	}
	return ""
}

func wordsOf(text string) []string {
	var words []string
	var current []rune
	flush := func() {
		if len(current) > 0 {
			words = append(words, strings.ToLower(string(current)))
			current = nil
		}
	}
	runes := []rune(text)
	for index, char := range runes {
		if !unicode.IsLetter(char) {
			flush()
			continue
		}
		previousLower := index > 0 && unicode.IsLower(runes[index-1])
		nextLower := index+1 < len(runes) && unicode.IsLower(runes[index+1])
		previousUpper := index > 0 && unicode.IsUpper(runes[index-1])
		if unicode.IsUpper(char) && (previousLower || previousUpper && nextLower) {
			flush()
		}
		current = append(current, char)
	}
	flush()
	return words
}

func (s *purityScan) deadExemptions() []string {
	var dead []string
	listed := append(genericPluginNames(), strings.Fields(setupLotExemption)...)
	for _, exempted := range slices.Concat(exemptPaths(), exemptIdentifiers(), exemptTexts()) {
		listed = append(listed, exempted.String())
	}
	for _, name := range listed {
		if !s.used[name] {
			dead = append(dead, name)
		}
	}
	return dead
}

func TestTheHostNamesNoPluginOrVendor(t *testing.T) {
	scan, err := newPurityScan(os.DirFS("."))
	if err != nil {
		t.Fatal(err)
	}
	if err := scan.run(); err != nil {
		t.Fatal(err)
	}
	for _, fault := range scan.faults {
		t.Error(fault)
	}
	for _, name := range scan.deadExemptions() {
		t.Errorf("the exemption %q matches nothing: remove it", name)
	}
}

const purityPluginsFixture = `package main

import (
	_ "github.com/Herrscherd/herrscher-acme-backend"
	_ "github.com/Herrscherd/herrscher-mail"
	_ "example.test/outside-plugin"
	_ "github.com/Herrscherd/herrscher/plugins/terminal"
)
`

func TestThePurityScanFindsEveryForbiddenMention(t *testing.T) {
	cases := map[string]struct {
		file   string
		source string
	}{
		"plugin import in a deep test": {"core/a/b/deep_test.go", "package b\nimport _ \"github.com/Herrscherd/herrscher-mail\"\n"},
		"import below a plugin module": {"core/a.go", "package core\nimport _ \"github.com/Herrscherd/herrscher-mail/mailapi\"\n"},
		"import of a third party one":  {"core/a.go", "package core\nimport _ \"example.test/outside-plugin\"\n"},
		"import of an uninstalled one": {"core/a.go", "package core\nimport _ \"github.com/Herrscherd/herrscher-elsewhere\"\n"},
		"import of the in-tree plugin": {"serve.go", "package main\nimport _ \"github.com/Herrscherd/herrscher/plugins/terminal/tui\"\n"},
		"import alias":                 {"core/a.go", "package core\nimport acme \"fmt\"\n"},
		"identifier":                   {"core/a.go", "package core\nfunc openAcmeSession() {}\n"},
		"short vendor identifier":      {"core/a.go", "package core\nvar useGPTKey bool\n"},
		"string":                       {"core/a.go", "package core\nconst name = \"the Acme CLI\"\n"},
		"generic name as a module":     {"core/a.go", "package core\nconst name = \"herrscher-mail\"\n"},
		"generic name on its own":      {"core/a.go", "package core\nconst extractor = \"llm\"\n"},
		"setting of a connector":       {"core/a.go", "package core\nconst key = \"mail_instances\"\n"},
		"broker of a connector":        {"core/a.go", "package core\nfunc mailBroker() {}\n"},
		"account of a backend":         {"core/a.go", "package core\ntype CursorAccount struct{}\n"},
		"comment":                      {"core/a.go", "package core\n// like acme does\n"},
		"catalogue text":               {"core/locales/en.json", `[{"id":"a.b","other":"Sign in to Acme"}]`},
		"catalogue key":                {"core/locales/en.json", `[{"id":"a.acme","other":"Sign in"}]`},
		"plural catalogue text":        {"core/locales/en.json", `[{"id":"a.b","one":"one Acme","other":"many"}]`},
		"test data":                    {"core/testdata/state.json", `{"vendor": "acme"}`},
		"file name":                    {"core/acme_test.go", "package core\n"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if faults := purityFaults(t, tc.file, tc.source); len(faults) == 0 {
				t.Fatalf("%s passed, want it refused:\n%s", tc.file, tc.source)
			}
		})
	}
}

func TestThePurityScanLeavesGenericWordsAlone(t *testing.T) {
	const source = "package core\n" +
		"import _ \"github.com/Herrscherd/herrscher-contracts\"\n" +
		"import _ \"github.com/charmbracelet/bubbletea\"\n" +
		"// the cursor of the mail orchestrator\n" +
		"const ErrCloneUnsupported = \"https://github.com/Herrscherd/herrscher\"\n"
	if faults := purityFaults(t, "core/a.go", source); len(faults) > 0 {
		t.Fatalf("faults = %v, want none", faults)
	}
}

func TestThePurityScanReportsADeadExemption(t *testing.T) {
	scan, err := newPurityScan(fstest.MapFS{pluginImportsFile: {Data: []byte(purityPluginsFixture)}})
	if err != nil {
		t.Fatal(err)
	}
	if err := scan.run(); err != nil {
		t.Fatal(err)
	}
	dead := scan.deadExemptions()
	if !slices.Contains(dead, "HostErrCloneFailed") || !slices.Contains(dead, "cursor") || slices.Contains(dead, "mail") {
		t.Fatalf("dead exemptions = %v, want every one but mail, which the fixture has", dead)
	}
}

func purityFaults(t *testing.T, file, source string) []string {
	t.Helper()
	scan, err := newPurityScan(fstest.MapFS{
		pluginImportsFile: {Data: []byte(purityPluginsFixture)},
		file:              {Data: []byte(source)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := scan.run(); err != nil {
		t.Fatal(err)
	}
	return scan.faults
}
