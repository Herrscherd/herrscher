package layering

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

const (
	moduleRoot     = "../.."
	modulePath     = "github.com/Herrscherd/herrscher"
	moduleFile     = "go.mod"
	goFileSuffix   = ".go"
	testFileSuffix = "_test.go"
	testPackageEnd = "test"
)

type dependency struct {
	from string
	to   string
}

func (d dependency) String() string {
	return d.from + " -> " + d.to
}

func TestEveryPackageImportsOnlyWhatItsLayerAllows(t *testing.T) {
	imports, err := productionImports(os.DirFS(moduleRoot))
	if err != nil {
		t.Fatal(err)
	}
	for _, fault := range faults(placements(), imports, exemptions()) {
		t.Error(fault)
	}
}

func TestEveryPackageIsPlacedOnce(t *testing.T) {
	seen := make(map[string]int)
	for _, packages := range layers() {
		for _, name := range packages {
			seen[name]++
		}
	}
	for _, packages := range contexts() {
		for _, name := range packages {
			seen[name]++
		}
	}
	for _, name := range slices.Sorted(maps.Keys(seen)) {
		if seen[name] > 1 {
			t.Errorf("%s is placed %d times", name, seen[name])
		}
	}
}

func TestAFaultIsReportedForEachBrokenRule(t *testing.T) {
	placed := map[string]placement{
		"shared":   {layer: common},
		"billing":  {layer: domain, context: "billing"},
		"invoices": {layer: domain, context: "billing"},
		"shipping": {layer: domain, context: "shipping"},
		"store":    {layer: storage},
		"host":     {layer: assembly},
		"main":     {layer: edge},
		"fixture":  {layer: tooling},
	}
	packages := slices.Sorted(maps.Keys(placed))
	allowed := map[string][]string{
		"shared":   {"shared"},
		"billing":  {"billing", "invoices", "shared"},
		"invoices": {"billing", "invoices", "shared"},
		"shipping": {"shared", "shipping"},
		"store":    {"billing", "invoices", "shared", "shipping", "store"},
		"host":     {"billing", "host", "invoices", "shared", "shipping", "store"},
		"main":     {"billing", "host", "invoices", "main", "shared", "shipping", "store"},
		"fixture":  packages,
	}
	for _, from := range packages {
		for _, to := range packages {
			t.Run(from+" imports "+to, func(t *testing.T) {
				found := faults(placed, onlyDependency(placed, from, to), nil)
				if want := !slices.Contains(allowed[from], to); (len(found) > 0) != want {
					t.Errorf("refused = %t, want %t: %v", len(found) > 0, want, found)
				}
			})
		}
	}
}

func TestAnUnplacedPackageIsRefused(t *testing.T) {
	found := faults(nil, map[string][]string{"core/newcomer": nil}, nil)
	if want := []string{"core/newcomer has no layer: place it in table_test.go"}; !slices.Equal(found, want) {
		t.Errorf("faults = %q, want %q", found, want)
	}
}

func TestImportingAnUnplacedPackageIsRefused(t *testing.T) {
	placed := map[string]placement{"core/host": {layer: assembly}}
	found := faults(placed, map[string][]string{"core/host": {"tools/check"}}, nil)
	if want := []string{"core/host -> tools/check: tools/check has no layer"}; !slices.Equal(found, want) {
		t.Errorf("faults = %q, want %q", found, want)
	}
}

func TestAPlacementWithoutPackageIsRefused(t *testing.T) {
	found := faults(map[string]placement{"core/gone": {layer: common}}, nil, nil)
	if want := []string{"core/gone is placed but holds no production code: remove it from table_test.go"}; !slices.Equal(found, want) {
		t.Errorf("faults = %q, want %q", found, want)
	}
}

func TestAnExemptionCoversItsDependencyAndDiesWithIt(t *testing.T) {
	placed := map[string]placement{
		"billing": {layer: domain, context: "billing"},
		"store":   {layer: storage},
	}
	exempted := map[dependency]string{{from: "billing", to: "store"}: "until billing declares its port"}
	if found := faults(placed, onlyDependency(placed, "billing", "store"), exempted); len(found) > 0 {
		t.Errorf("an exempted dependency is refused: %q", found)
	}
	found := faults(placed, map[string][]string{"billing": nil, "store": nil}, exempted)
	if want := []string{"the exemption billing -> store matches nothing: remove it"}; !slices.Equal(found, want) {
		t.Errorf("faults = %q, want %q", found, want)
	}
}

func TestProductionImportsReadsTheModuleAndNothingElse(t *testing.T) {
	root := fstest.MapFS{
		"main.go":                 source(modulePath + "/core/a"),
		"core/a/a.go":             source(modulePath+"/core/b", "fmt"),
		"core/a/a_windows.go":     source(modulePath + "/core/c"),
		"core/a/a_test.go":        source(modulePath + "/core/d"),
		"core/a/testdata/x.go":    source(modulePath + "/core/e"),
		"core/atest/fake.go":      source(modulePath + "/core/a"),
		"docs/readme.md":          {Data: []byte("text")},
		".cache/x.go":             source(modulePath + "/core/f"),
		"nested/go.mod":           {Data: []byte("module nested")},
		"nested/x.go":             source(modulePath + "/core/g"),
		"tools/check/main.go":     source(modulePath + "/core/h"),
		"onlytests/thing_test.go": source(modulePath + "/core/i"),
	}
	got, err := productionImports(root)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		".":          {"core/a"},
		"core/a":     {"core/b", "core/c"},
		"core/atest": {"core/a"},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("imports = %v, want %v", got, want)
	}
}

func onlyDependency(placed map[string]placement, from, to string) map[string][]string {
	imports := make(map[string][]string, len(placed))
	for name := range placed {
		imports[name] = nil
	}
	imports[from] = []string{to}
	return imports
}

func source(imports ...string) *fstest.MapFile {
	var text strings.Builder
	text.WriteString("package fixture\n")
	for _, imported := range imports {
		fmt.Fprintf(&text, "import _ %q\n", imported)
	}
	return &fstest.MapFile{Data: []byte(text.String())}
}

func placements() map[string]placement {
	placed := make(map[string]placement)
	for level, packages := range layers() {
		for _, name := range packages {
			placed[name] = placement{layer: level}
		}
	}
	for context, packages := range contexts() {
		for _, name := range packages {
			placed[name] = placement{layer: domain, context: context}
		}
	}
	return placed
}

func placementOf(placed map[string]placement, name string) (placement, bool) {
	if strings.HasSuffix(name, testPackageEnd) {
		return placement{layer: tooling}, true
	}
	found, ok := placed[name]
	return found, ok
}

func faults(placed map[string]placement, imports map[string][]string, exempted map[dependency]string) []string {
	var found []string
	used := make(map[dependency]bool)
	for _, from := range slices.Sorted(maps.Keys(imports)) {
		importer, ok := placementOf(placed, from)
		if !ok {
			found = append(found, from+" has no layer: place it in table_test.go")
			continue
		}
		for _, to := range imports[from] {
			broken := dependency{from: from, to: to}
			imported, ok := placementOf(placed, to)
			if !ok {
				found = append(found, fmt.Sprintf("%s: %s has no layer", broken, to))
				continue
			}
			if importer.mayImport(imported) {
				continue
			}
			if _, spared := exempted[broken]; spared {
				used[broken] = true
				continue
			}
			found = append(found, fmt.Sprintf("%s: %s must not import %s", broken, importer, imported))
		}
	}
	return append(found, leftovers(placed, imports, exempted, used)...)
}

func leftovers(placed map[string]placement, imports map[string][]string, exempted map[dependency]string, used map[dependency]bool) []string {
	var found []string
	for _, name := range slices.Sorted(maps.Keys(placed)) {
		if _, ok := imports[name]; !ok {
			found = append(found, name+" is placed but holds no production code: remove it from table_test.go")
		}
	}
	for spared := range exempted {
		if !used[spared] {
			found = append(found, fmt.Sprintf("the exemption %s matches nothing: remove it", spared))
		}
	}
	slices.Sort(found)
	return found
}

func productionImports(root fs.FS) (map[string][]string, error) {
	imports := make(map[string][]string)
	err := fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return enterDirectory(root, name)
		}
		if !strings.HasSuffix(name, goFileSuffix) || strings.HasSuffix(name, testFileSuffix) {
			return nil
		}
		return addImports(imports, root, name)
	})
	for name := range imports {
		slices.Sort(imports[name])
		imports[name] = slices.Compact(imports[name])
	}
	return imports, err
}

func enterDirectory(root fs.FS, name string) error {
	if name == "." {
		return nil
	}
	if strings.HasPrefix(path.Base(name), ".") || path.Base(name) == "testdata" || name == "tools" || name == "e2e" {
		return fs.SkipDir
	}
	if _, err := fs.Stat(root, path.Join(name, moduleFile)); err == nil {
		return fs.SkipDir
	}
	return nil
}

func addImports(imports map[string][]string, root fs.FS, name string) error {
	text, err := fs.ReadFile(root, name)
	if err != nil {
		return err
	}
	file, err := parser.ParseFile(token.NewFileSet(), name, text, parser.ImportsOnly)
	if err != nil {
		return err
	}
	from := path.Dir(name)
	found := imports[from]
	for _, spec := range file.Imports {
		imported, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return err
		}
		if within, ok := strings.CutPrefix(imported, modulePath+"/"); ok {
			found = append(found, within)
		}
	}
	imports[from] = found
	return nil
}
