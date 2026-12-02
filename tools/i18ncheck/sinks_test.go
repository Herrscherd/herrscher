package main

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func textsOf(found []finding) []string {
	texts := make([]string, 0, len(found))
	for _, sentence := range found {
		texts = append(texts, sentence.text)
	}
	slices.Sort(texts)
	return texts
}

func collectMutant(t *testing.T, directory, file, source string) map[string][]finding {
	t.Helper()
	root := t.TempDir()
	target := filepath.Join(root, filepath.FromSlash(directory))
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, file), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	found, err := collect(root, []string{directory})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestExtendedFixtureFindsExactlyTheSentences(t *testing.T) {
	t.Parallel()
	found, err := collect("testdata/extended", []string{"manage", "core/cli", "core/host", "core/internal/manager", "plugins/terminal"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"manage": {
			"Count: ",
			"Route policy was changed",
			"Session  was stopped",
			"Session stopped unexpectedly",
			"Session stopped unexpectedly",
			"The reply was cut short",
			"The session has stopped",
		},
		"core/cli":              {"cli: programmer message outside the list", "needs a value", "unknown command"},
		"core/host":             {"no session is running here"},
		"core/internal/manager": {"manager has no active lease"},
		"plugins/terminal":      {"plugin has no terminal surface"},
	}
	for key, texts := range want {
		if got := textsOf(found[key]); !slices.Equal(got, texts) {
			t.Errorf("%s: got %q, want %q", key, got, texts)
		}
	}
	for key, sentences := range found {
		if _, expected := want[key]; !expected && len(sentences) > 0 {
			t.Errorf("%s: unexpected findings %q", key, textsOf(sentences))
		}
	}
}

func TestProgrammerErrorsListIsExplicit(t *testing.T) {
	t.Parallel()
	var texts []string
	for _, entry := range exemptions() {
		if entry.why != programmerError {
			continue
		}
		if entry.directory != "core/cli" || entry.file != "registry.go" {
			t.Errorf("programmer error %q is outside core/cli/registry.go", entry.text)
		}
		texts = append(texts, entry.text)
	}
	want := []string{"cli: command with empty path", "cli: duplicate command", "command %q: %w", "param %q: %w"}
	if !slices.Equal(texts, want) {
		t.Fatalf("programmer errors %q, want exactly %q", texts, want)
	}
}

func TestProgrammerErrorIsCountedOutsideItsFile(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "elsewhere.go", "package manage\n\nvar errTwice = errors.New(\"cli: duplicate command\")\n")
	if got := textsOf(found["manage"]); !slices.Equal(got, []string{"cli: duplicate command"}) {
		t.Fatalf("the programmer exemption leaked outside core/cli/registry.go: %q", got)
	}
}

func TestMutationsOnePerExtension(t *testing.T) {
	t.Parallel()
	for name, mutant := range map[string]struct {
		directory string
		file      string
		source    string
		want      string
	}{
		"key value on a model flash": {
			directory: "manage",
			file:      "mutant.go",
			source:    "package manage\n\nfunc mutant(m *model) {\n\tm.tr = model{flash: \"Clipboard handed over to the terminal\"}\n}\n",
			want:      "Clipboard handed over to the terminal",
		},
		"key value on a contracts event text": {
			directory: "manage",
			file:      "mutant.go",
			source:    "package manage\n\nvar mutant = contracts.Event{T: \"notice\", Text: \"The upload was refused\"}\n",
			want:      "The upload was refused",
		},
		"binary concatenation of strings": {
			directory: "manage",
			file:      "mutant.go",
			source:    "package manage\n\nfunc mutant(m *model, name string) {\n\tm.flash = \"Upload of \" + name + \" was refused\"\n}\n",
			want:      "Upload of  was refused",
		},
		"package constant reaching a sink": {
			directory: "manage",
			file:      "mutant.go",
			source:    "package manage\n\nconst refusedNotice = \"The upload was refused\"\n\nfunc mutant(m *model) {\n\tm.flash = refusedNotice\n}\n",
			want:      "The upload was refused",
		},
		"contracts text argument": {
			directory: "manage",
			file:      "mutant.go",
			source:    "package manage\n\nvar mutant = contracts.Text(\"Reason\", \"The upload was refused\")\n",
			want:      "The upload was refused",
		},
		"help text of a command": {
			directory: "manage",
			file:      "mutant.go",
			source:    "package manage\n\nvar mutant = contracts.New(\"upload\", \"retry\").Help(\"Start the upload again\")\n",
			want:      "Start the upload again",
		},
		"help text of a param": {
			directory: "manage",
			file:      "mutant.go",
			source:    "package manage\n\nvar mutant = contracts.New(\"upload\").Param(\"name\", \"Name of the upload to retry\", true)\n",
			want:      "Name of the upload to retry",
		},
		"help text of a value param": {
			directory: "manage",
			file:      "mutant.go",
			source:    "package manage\n\nvar mutant = contracts.New(\"upload\").ValueParam(\"name\", \"Name of the upload to retry\", true)\n",
			want:      "Name of the upload to retry",
		},
		"core host scope": {
			directory: "core/host",
			file:      "mutant.go",
			source:    "package host\n\nvar errMutant = errors.New(\"the upload was refused\")\n",
			want:      "the upload was refused",
		},
		"core internal manager scope": {
			directory: "core/internal/manager",
			file:      "mutant.go",
			source:    "package manager\n\nvar errMutant = errors.New(\"the upload was refused\")\n",
			want:      "the upload was refused",
		},
		"plugins terminal scope": {
			directory: "plugins/terminal",
			file:      "mutant.go",
			source:    "package terminal\n\nvar errMutant = errors.New(\"the upload was refused\")\n",
			want:      "the upload was refused",
		},
		"joined literal list": {
			directory: "manage",
			file:      "mutant.go",
			source:    "package manage\n\nfunc mutant(m *model) {\n\tm.flash = strings.Join([]string{\"Session\", \"was\", \"stopped\"}, \" \")\n}\n",
			want:      "Session was stopped",
		},
		"format passed as a parameter": {
			directory: "manage",
			file:      "mutant.go",
			source:    "package manage\n\nfunc mutant(m *model, format string) {\n\tm.flash = fmt.Sprintf(format, 3)\n}\n",
			want:      dynamicFormatText,
		},
		"banner flash field": {
			directory: "manage",
			file:      "mutant.go",
			source:    "package manage\n\nfunc mutant(m *model) {\n\tm.bannerFlash = \"The upload was refused\"\n}\n",
			want:      "The upload was refused",
		},
		"status field": {
			directory: "manage",
			file:      "mutant.go",
			source:    "package manage\n\nfunc mutant(m *model) {\n\tm.status = \"The upload was refused\"\n}\n",
			want:      "The upload was refused",
		},
		"contracts arg value": {
			directory: "manage",
			file:      "mutant.go",
			source:    "package manage\n\nvar mutant = contracts.Arg{Name: \"Reason\", Value: \"The upload was refused\"}\n",
			want:      "The upload was refused",
		},
		"programmer message not in the closed list": {
			directory: "core/cli",
			file:      "registry.go",
			source:    "package cli\n\nvar errMutant = errors.New(\"cli: duplicate command again\")\n",
			want:      "cli: duplicate command again",
		},
	} {
		found := collectMutant(t, mutant.directory, mutant.file, mutant.source)
		if got := textsOf(found[mutant.directory]); !slices.Contains(got, mutant.want) {
			t.Errorf("%s: %q not found in %q", name, mutant.want, got)
		}
	}
}

func TestCyclicConstantsDoNotLoop(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "cycle.go", "package manage\n\nconst pingNotice = pongNotice\n\nconst pongNotice = pingNotice\n\nconst selfNotice = selfNotice\n\nfunc mutant(m *model) {\n\tm.flash = pingNotice\n\tm.flash = selfNotice\n}\n")
	if got := textsOf(found["manage"]); len(got) != 0 {
		t.Fatalf("a cyclic constant produced findings %q", got)
	}
}

func TestProgrammerErrorNeedsAPathBoundary(t *testing.T) {
	t.Parallel()
	const message = "cli: duplicate command"
	if !isExempt(token.Position{Filename: "/work/core/cli/registry.go"}, message, shapeError) {
		t.Fatal("the programmer message in core/cli/registry.go is not exempt")
	}
	if isExempt(token.Position{Filename: "/work/xcore/cli/registry.go"}, message, shapeError) {
		t.Fatal("a file whose path only ends with core/cli/registry.go is exempt")
	}
}

func TestExemptionReasonsAreClosed(t *testing.T) {
	t.Parallel()
	unknown := []exemption{{directory: "manage", file: "x.go", text: "a b", why: reasonUnknown}}
	if err := validateExemptions(unknown); !errors.Is(err, errUnknownReason) {
		t.Fatalf("an exemption without a known reason passed validation: %v", err)
	}
	bare := []exemption{{directory: "manage", file: "x.go", text: "read config", why: technicalWrap}}
	if err := validateExemptions(bare); !errors.Is(err, errWrapNotFormat) {
		t.Fatalf("a technical wrap that does not end with %%w passed validation: %v", err)
	}
	if err := validateExemptions(exemptions()); err != nil {
		t.Fatalf("the repository exemptions are refused: %v", err)
	}
}

func TestModelContextAdmitsOnlyPlainText(t *testing.T) {
	t.Parallel()
	if !modelContext.known() {
		t.Fatal("the model context reason is not a known reason")
	}
	if !modelContext.admits(shapeModel) {
		t.Fatal("the model context reason refuses the text built for the model")
	}
	for _, kind := range []shape{shapeOther, shapeSentinel, shapeError, shapeStatus} {
		if modelContext.admits(kind) {
			t.Fatalf("the model context reason admits shape %d", kind)
		}
	}
}

func TestModelContextIsBoundToItsBuilder(t *testing.T) {
	t.Parallel()
	built := collectMutant(t, "core/internal/manager", "handoff.go", "package manager\n\nfunc build() string {\n\tvar text strings.Builder\n\ttext.WriteString(\"[Conversation resumed after a model change. Context of the earlier thread below; continue it.]\\n\")\n\tfmt.Fprintf(&text, \"(%d earlier turns elided)\\n\", 3)\n\treturn text.String()\n}\n")
	if got := textsOf(built["core/internal/manager"]); len(got) != 0 {
		t.Fatalf("the context built for the model in its builder was reported: %q", got)
	}
	shown := collectMutant(t, "core/internal/manager", "handoff.go", "package manager\n\nfunc show() {\n\tfmt.Fprintf(os.Stderr, \"(%d earlier turns elided)\\n\", 3)\n}\n")
	if got := textsOf(shown["core/internal/manager"]); !slices.Equal(got, []string{"(%d earlier turns elided)\n"}) {
		t.Fatalf("the same text printed to a display stream was exempt: got %q", got)
	}
}

func TestWriteMethodsBuiltinsAndArgumentsAreSinks(t *testing.T) {
	t.Parallel()
	for name, mutant := range map[string]struct {
		source string
		want   string
	}{
		"WriteString on os.Stderr": {
			source: "package manage\n\nfunc mutant() {\n\tos.Stderr.WriteString(\"The upload was refused\")\n}\n",
			want:   "The upload was refused",
		},
		"WriteString on a buffered writer": {
			source: "package manage\n\nfunc mutant(w *bufio.Writer) {\n\tw.WriteString(\"The run failed\")\n}\n",
			want:   "The run failed",
		},
		"WriteByte": {
			source: "package manage\n\nfunc mutant(w *bufio.Writer) {\n\tw.WriteByte(\"The upload was refused\")\n}\n",
			want:   "The upload was refused",
		},
		"WriteRune": {
			source: "package manage\n\nfunc mutant(w *bufio.Writer) {\n\tw.WriteRune(\"The upload was refused\")\n}\n",
			want:   "The upload was refused",
		},
		"print": {
			source: "package manage\n\nfunc mutant() {\n\tprint(\"The upload was refused\")\n}\n",
			want:   "The upload was refused",
		},
		"println": {
			source: "package manage\n\nfunc mutant() {\n\tprintln(\"The upload was refused\")\n}\n",
			want:   "The upload was refused",
		},
		"Printf literal after the format": {
			source: "package manage\n\nfunc mutant() {\n\tfmt.Printf(\"%s\\n\", \"The dataset was not loaded\")\n}\n",
			want:   "The dataset was not loaded",
		},
		"Fprintf literal after the format": {
			source: "package manage\n\nfunc mutant(stderr io.Writer) {\n\tfmt.Fprintf(stderr, \"%s\\n\", \"The dataset was not loaded\")\n}\n",
			want:   "The dataset was not loaded",
		},
	} {
		found := collectMutant(t, "manage", "mutant.go", mutant.source)
		if got := textsOf(found["manage"]); !slices.Contains(got, mutant.want) {
			t.Errorf("%s: %q not found in %q", name, mutant.want, got)
		}
	}
}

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

func TestStandardStreamAndLogPrintsAreSinks(t *testing.T) {
	t.Parallel()
	for name, mutant := range map[string]struct {
		source string
		want   string
	}{
		"fmt.Println": {
			source: "package manage\n\nfunc mutant() {\n\tfmt.Println(\"The upload was refused\")\n}\n",
			want:   "The upload was refused",
		},
		"fmt.Printf format": {
			source: "package manage\n\nfunc mutant() {\n\tfmt.Printf(\"The upload was refused\\n\")\n}\n",
			want:   "The upload was refused\n",
		},
		"fmt.Fprintln to os.Stderr": {
			source: "package manage\n\nfunc mutant() {\n\tfmt.Fprintln(os.Stderr, \"The upload was refused\")\n}\n",
			want:   "The upload was refused",
		},
		"fmt.Fprintf to os.Stdout": {
			source: "package manage\n\nfunc mutant() {\n\tfmt.Fprintf(os.Stdout, \"The upload was refused\")\n}\n",
			want:   "The upload was refused",
		},
		"log.Print": {
			source: "package manage\n\nfunc mutant() {\n\tlog.Print(\"The upload was refused\")\n}\n",
			want:   "The upload was refused",
		},
		"log.Printf": {
			source: "package manage\n\nfunc mutant() {\n\tlog.Printf(\"The upload was refused: %s\", reason)\n}\n",
			want:   "The upload was refused: %s",
		},
		"log.Println": {
			source: "package manage\n\nfunc mutant() {\n\tlog.Println(\"The upload was refused\")\n}\n",
			want:   "The upload was refused",
		},
		"log.Fatal": {
			source: "package manage\n\nfunc mutant() {\n\tlog.Fatal(\"The upload was refused\")\n}\n",
			want:   "The upload was refused",
		},
		"log.Fatalf": {
			source: "package manage\n\nfunc mutant() {\n\tlog.Fatalf(\"The upload was refused: %s\", reason)\n}\n",
			want:   "The upload was refused: %s",
		},
		"log.Fatalln": {
			source: "package manage\n\nfunc mutant() {\n\tlog.Fatalln(\"The upload was refused\")\n}\n",
			want:   "The upload was refused",
		},
		"log.Panic": {
			source: "package manage\n\nfunc mutant() {\n\tlog.Panic(\"The upload was refused\")\n}\n",
			want:   "The upload was refused",
		},
		"log.Panicf": {
			source: "package manage\n\nfunc mutant() {\n\tlog.Panicf(\"The upload was refused: %s\", reason)\n}\n",
			want:   "The upload was refused: %s",
		},
		"log.Panicln": {
			source: "package manage\n\nfunc mutant() {\n\tlog.Panicln(\"The upload was refused\")\n}\n",
			want:   "The upload was refused",
		},
		"Logger.Println": {
			source: "package manage\n\nfunc mutant(logger *log.Logger) {\n\tlogger.Println(\"The upload was refused\")\n}\n",
			want:   "The upload was refused",
		},
		"Logger.Fatalf": {
			source: "package manage\n\nfunc mutant(logger *log.Logger) {\n\tlogger.Fatalf(\"The upload was refused: %s\", reason)\n}\n",
			want:   "The upload was refused: %s",
		},
		"Logger.Panic": {
			source: "package manage\n\nfunc mutant(logger *log.Logger) {\n\tlogger.Panic(\"The upload was refused\")\n}\n",
			want:   "The upload was refused",
		},
	} {
		found := collectMutant(t, "manage", "mutant.go", mutant.source)
		if got := textsOf(found["manage"]); !slices.Contains(got, mutant.want) {
			t.Errorf("%s: %q not found in %q", name, mutant.want, got)
		}
	}
}

func TestErrorfShownByPrintlnIsReportedInItsDirectory(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "plugins/terminal/tui", "image_fetch.go", "package tui\n\nfunc mutant(x string, err error) {\n\tfmt.Println(fmt.Errorf(\"fetch %s: %w\", x, err))\n}\n")
	if got := textsOf(found["plugins/terminal/tui"]); !slices.Equal(got, []string{"fetch %s: %w"}) {
		t.Fatalf("an Errorf shown by Println was not reported once: got %q", got)
	}
}

func TestOutputAndPanicAreSinks(t *testing.T) {
	t.Parallel()
	for name, mutant := range map[string]struct {
		source string
		want   []string
	}{
		"log.Output": {
			source: "package manage\n\nfunc mutant() {\n\tlog.Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"Logger.Output parameter": {
			source: "package manage\n\nfunc mutant(logger *log.Logger) {\n\tlogger.Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"Logger.Output from log.New": {
			source: "package manage\n\nfunc mutant() {\n\tlogger := log.New(os.Stderr, \"\", 0)\n\tlogger.Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"Logger.Output from log.Default": {
			source: "package manage\n\nfunc mutant() {\n\tlog.Default().Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"Logger.Output package variable": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant() {\n\tlogger.Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"panic literal": {
			source: "package manage\n\nfunc mutant() {\n\tpanic(\"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"panic of a formatted message": {
			source: "package manage\n\nfunc mutant(x string) {\n\tpanic(fmt.Sprintf(\"The run failed: %s\", x))\n}\n",
			want:   []string{"The run failed: %s"},
		},
		"panic of a local errors.New": {
			source: "package manage\n\nfunc mutant() {\n\terr := errors.New(\"The run failed\")\n\tpanic(err)\n}\n",
			want:   []string{"The run failed"},
		},
		"panic of a local literal": {
			source: "package manage\n\nfunc mutant() {\n\tmessage := \"The run failed\"\n\tpanic(message)\n}\n",
			want:   []string{"The run failed"},
		},
		"Logger.Output from a log.New chain": {
			source: "package manage\n\nfunc mutant() {\n\tlog.New(os.Stderr, \"\", 0).Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"Logger.Output declared as a pointer in a function": {
			source: "package manage\n\nfunc mutant() {\n\tvar logger *log.Logger\n\tlogger.Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"Logger.Output declared as a value": {
			source: "package manage\n\nfunc mutant() {\n\tvar logger log.Logger\n\tlogger.Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"Logger.Output parameter of value type": {
			source: "package manage\n\nfunc mutant(logger log.Logger) {\n\tlogger.Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"logger réaffecté par = reste rapporté": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant() {\n\tlogger = nil\n\tlogger.Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"logger réaffecté par range = reste rapporté": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant(items []string) {\n\tfor logger = range items {\n\t\tlogger.Output(2, \"The run failed\")\n\t}\n}\n",
			want:   []string{"The run failed"},
		},
		"parameter of a closure does not mask the logger of its block": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant() {\n\tshow := func(logger report) {\n\t\t_ = logger\n\t}\n\tshow(report{})\n\tlogger.Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"parameter masking a package logger": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant(logger report) {\n\tlogger.Output(2, \"The export is ready\")\n}\n",
			want:   nil,
		},
		"range variable masking a package logger": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant(items []report) {\n\tfor logger := range items {\n\t\tlogger.Output(2, \"The export is ready\")\n\t}\n}\n",
			want:   nil,
		},
		"message of a closure reaching an enclosing local": {
			source: "package manage\n\nfunc mutant() {\n\tmessage := \"The run failed\"\n\tfunc() {\n\t\tpanic(message)\n\t}()\n}\n",
			want:   []string{"The run failed"},
		},
		"parameter of a sibling closure is not the errors.New of another": {
			source: "package manage\n\nfunc mutant() {\n\tg := func() {\n\t\terr := errors.New(\"The run failed\")\n\t\t_ = err\n\t}\n\th := func(err error) {\n\t\tpanic(err)\n\t}\n\t_, _ = g, h\n}\n",
			want:   []string{"The run failed"},
		},
	} {
		found := collectMutant(t, "manage", "mutant.go", mutant.source)
		if got := textsOf(found["manage"]); !slices.Equal(got, mutant.want) {
			t.Errorf("%s: got %q, want %q", name, got, mutant.want)
		}
	}
}

func TestPackageLoggerIsMaskedByALocalOfTheSameName(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "mutant.go", "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\ntype report struct{}\n\nfunc (report) Output(level int, text string) {}\n\nfunc masked() {\n\tlogger := report{}\n\tlogger.Output(2, \"The export is ready\")\n}\n\nfunc unmasked() {\n\tlogger.Output(2, \"The run failed\")\n}\n")
	if got := textsOf(found["manage"]); !slices.Equal(got, []string{"The run failed"}) {
		t.Fatalf("a local value masking the package logger was reported, or the package logger was lost: got %q", got)
	}
}

func TestNameDeclaredAsLoggerAndAsValueInOneDeclarationIsNotSeen(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "mutant.go", "package manage\n\ntype report struct{}\n\nfunc (report) Output(level int, text string) {}\n\nfunc mutant(l *log.Logger) {\n\tif true {\n\t\tvar l report\n\t\tl.Output(2, \"The export is ready\")\n\t}\n}\n")
	if got := textsOf(found["manage"]); len(got) != 0 {
		t.Fatalf("a name bound both as a logger and as a value was reported: got %q", got)
	}
}

func TestOutputOfANonLoggerIsNotASink(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "mutant.go", "package manage\n\ntype report struct{}\n\nfunc (report) Output(text string) {}\n\ntype journal struct{}\n\nfunc (journal) Output(level int, text string) {}\n\nfunc mutant(r report, j journal) {\n\tr.Output(\"The export is ready\")\n\tj.Output(2, \"The export is ready\")\n\tredact.Output(2, \"The run failed\")\n}\n")
	if got := textsOf(found["manage"]); len(got) != 0 {
		t.Fatalf("an Output that is not a logger's was reported: got %q", got)
	}
}

func TestBuilderStringReachingDisplayIsReported(t *testing.T) {
	t.Parallel()
	shown := collectMutant(t, "manage", "mutant.go", "package manage\n\nfunc mutant() {\n\tvar text strings.Builder\n\ttext.WriteString(\"The run failed\")\n\tos.Stderr.WriteString(text.String())\n}\n")
	if got := textsOf(shown["manage"]); !slices.Equal(got, []string{"The run failed"}) {
		t.Fatalf("the text of a builder printed through String() was not reported: got %q", got)
	}
	modelText := collectMutant(t, "core/internal/manager", "handoff.go", "package manager\n\nfunc show() {\n\tvar text strings.Builder\n\tfmt.Fprintf(&text, \"(%d earlier turns elided)\\n\", 3)\n\tos.Stderr.WriteString(text.String())\n}\n")
	if got := textsOf(modelText["core/internal/manager"]); !slices.Equal(got, []string{"(%d earlier turns elided)\n"}) {
		t.Fatalf("model context printed through String() was exempt: got %q", got)
	}
}

func TestErrorfInsidePrintIsReportedOnce(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "mutant.go", "package manage\n\nfunc mutant(err error) {\n\tfmt.Println(fmt.Errorf(\"The run failed: %w\", err))\n}\n")
	if got := textsOf(found["manage"]); !slices.Equal(got, []string{"The run failed: %w"}) {
		t.Fatalf("a literal nested in Println was reported %d times: %q", len(got), got)
	}
}

func TestWriterOfAnyKindIsAShownSink(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "mutant.go", "package manage\n\nfunc mutant(buf *bytes.Buffer, w io.Writer) {\n\tfmt.Fprintln(buf, \"The upload was refused\")\n\tfmt.Fprintf(buf, \"The upload was refused\")\n\tio.WriteString(w, \"The run failed\")\n\tw.Write([]byte(\"The run failed\"))\n}\n")
	want := []string{"The run failed", "The run failed", "The upload was refused", "The upload was refused"}
	if got := textsOf(found["manage"]); !slices.Equal(got, want) {
		t.Fatalf("a write to a writer of any kind was not reported: got %q, want %q", got, want)
	}
}

func TestStreamParameterOfMembenchIsShown(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "tools/membench", "main.go", "package main\n\nfunc fail(stderr io.Writer) {\n\tfmt.Fprintln(stderr, \"The dataset was not loaded\")\n}\n")
	if got := textsOf(found["tools/membench"]); !slices.Equal(got, []string{"The dataset was not loaded"}) {
		t.Fatalf("a message written to an io.Writer parameter was not reported: %q", got)
	}
}

func TestPrintedSentinelIsReportedEvenWhenItsDeclarationIsExempt(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "tools/membench", "config.go", "package main\n\nvar errUsageRequested = errors.New(\"membench: usage requested\")\n\nfunc show(stderr io.Writer) {\n\tfmt.Fprintln(os.Stderr, errUsageRequested)\n\tfmt.Fprintln(stderr, errUsageRequested)\n}\n")
	want := []string{"membench: usage requested", "membench: usage requested"}
	if got := textsOf(found["tools/membench"]); !slices.Equal(got, want) {
		t.Fatalf("a sentinel printed to a stream was not reported: got %q, want %q", got, want)
	}
}

func TestSentinelNotPrintedIsStillExempt(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "tools/membench", "config.go", "package main\n\nvar errUsageRequested = errors.New(\"membench: usage requested\")\n\nfunc check(err error) bool {\n\treturn errors.Is(err, errUsageRequested)\n}\n")
	if got := textsOf(found["tools/membench"]); len(got) != 0 {
		t.Fatalf("a sentinel that is only compared was reported: %q", got)
	}
}

func TestStatusFieldOutsideTheClosedListIsReported(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "tools/membench", "main.go", "package main\n\nfunc mark(rep *report) {\n\trep.bannerstatus = \"The run failed\"\n}\n")
	if got := textsOf(found["tools/membench"]); !slices.Equal(got, []string{"The run failed"}) {
		t.Fatalf("a field that only ends in status was exempt as a wire value: %q", got)
	}
}

func TestStatusFieldsAreFrozen(t *testing.T) {
	t.Parallel()
	if want := []string{"Status"}; !slices.Equal(statusFields(), want) {
		t.Fatalf("the status fields changed: got %q, want %q", statusFields(), want)
	}
}

func TestLocalLiteralReachingTwoSinksIsReportedOnce(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "mutant.go", "package manage\n\nfunc mutant(m *model) error {\n\tmsg := \"The upload was refused\"\n\tm.flash = msg\n\treturn errors.New(msg)\n}\n")
	want := []string{"The upload was refused"}
	if got := textsOf(found["manage"]); !slices.Equal(got, want) {
		t.Fatalf("local literal findings %q, want %q", got, want)
	}
}

func TestLocalWithSeveralAssignmentsReportsEachValue(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "mutant.go", "package manage\n\nfunc mutant(m *model, late bool) {\n\tmsg := \"The upload was refused\"\n\tif late {\n\t\tmsg = \"The upload was cancelled\"\n\t}\n\tm.flash = msg\n}\n")
	got := textsOf(found["manage"])
	for _, want := range []string{"The upload was refused", "The upload was cancelled"} {
		if !slices.Contains(got, want) {
			t.Fatalf("%q not reported among %q", want, got)
		}
	}
}

func TestLocalDeclaredThenAssignedIsReported(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "mutant.go", "package manage\n\nfunc mutant(m *model, ok bool) {\n\tvar msg string\n\tif ok {\n\t\tmsg = \"Upload was refused by the server\"\n\t}\n\tm.flash = msg\n}\n")
	if got := textsOf(found["manage"]); !slices.Contains(got, "Upload was refused by the server") {
		t.Fatalf("the literal assigned to a declared local was not reported: %q", got)
	}
}

func TestLocalMixingLiteralAndCallReportsTheLiteral(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "mutant.go", "package manage\n\nfunc mutant(m *model, reason func() string, ok bool) {\n\tmsg := reason()\n\tif ok {\n\t\tmsg = \"Upload was refused by the server\"\n\t}\n\tm.flash = msg\n\tm.notice = reason()\n}\n")
	got := textsOf(found["manage"])
	if !slices.Contains(got, "Upload was refused by the server") {
		t.Fatalf("the literal next to a call was not reported: %q", got)
	}
	if len(got) != 1 {
		t.Fatalf("a call was reported as a sentence: %q", got)
	}
}

func TestWriterLocalToStandardStreamIsShown(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "mutant.go", "package manage\n\nfunc mutant() {\n\tout := os.Stdout\n\tfmt.Fprintln(out, \"The upload was refused\")\n}\n")
	if got := textsOf(found["manage"]); !slices.Contains(got, "The upload was refused") {
		t.Fatalf("a write through a local bound to os.Stdout was not reported: %q", got)
	}
}

func TestWriterLocalToBufferIsShown(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "mutant.go", "package manage\n\nfunc mutant(buf *bytes.Buffer) {\n\tout := buf\n\tfmt.Fprintln(out, \"The upload was refused\")\n}\n")
	if got := textsOf(found["manage"]); !slices.Equal(got, []string{"The upload was refused"}) {
		t.Fatalf("a write through a local bound to a buffer was not reported: %q", got)
	}
}

func TestLocalShadowsPackageConstant(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "mutant.go", "package manage\n\nconst refusedNotice = \"The upload was refused\"\n\nfunc mutant(m *model) {\n\trefusedNotice := \"The upload was cancelled\"\n\tm.flash = refusedNotice\n}\n")
	if got := textsOf(found["manage"]); !slices.Equal(got, []string{"The upload was cancelled"}) {
		t.Fatalf("the local did not shadow the package constant: %q", got)
	}
}

func TestLocalBuiltFromAFormatIsResolved(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "mutant.go", "package manage\n\nfunc mutant(m *model, name string) {\n\tmsg := fmt.Sprintf(\"Upload of %s was refused\", name)\n\tm.flash = msg\n}\n")
	if got := textsOf(found["manage"]); !slices.Equal(got, []string{"Upload of %s was refused"}) {
		t.Fatalf("a local built with fmt.Sprintf was not resolved to its format: %q", got)
	}
}

func TestJoinWithALocalAssignedAtRunTimeIsDynamic(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "mutant.go", "package manage\n\nfunc mutant(m *model, reason func() string) {\n\tmsg := reason()\n\tm.flash = msg + \" now\"\n}\n")
	got := textsOf(found["manage"])
	if !slices.Contains(got, dynamicJoinText) {
		t.Fatalf("a literal joined with a run-time local was not reported as dynamic: %q", got)
	}
	if slices.Contains(got, " now") {
		t.Fatalf("the fragment alone was reported as a sentence: %q", got)
	}
}

func TestJoinResolvesTheLocalUnion(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "mutant.go", "package manage\n\nfunc mutant(m *model, late bool, reason func() string) {\n\tmsg := \"The upload was refused\"\n\tif late {\n\t\tmsg = reason()\n\t}\n\tm.flash = msg + \" now\"\n}\n")
	got := textsOf(found["manage"])
	if !slices.Contains(got, "The upload was refused now") {
		t.Fatalf("the literal alternative of the local was not reported: %q", got)
	}
	if slices.Contains(got, " now") {
		t.Fatalf("the fragment alone was reported as a sentence: %q", got)
	}
}

func TestJoinOfRunTimeValuesWithoutProseIsNotReported(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "manage", "mutant.go", "package manage\n\nfunc mutant(m *model, note string, help func() string) {\n\tmsg := help()\n\tm.flash = msg + \"\\n\" + note\n}\n")
	if got := textsOf(found["manage"]); len(got) != 0 {
		t.Fatalf("a join of run-time values without words was reported: %q", got)
	}
}

func TestGatewayMenuPromptAndChoiceLabelAreSinks(t *testing.T) {
	t.Parallel()
	for name, mutant := range map[string]struct {
		source string
		want   string
	}{
		"Menu prompt": {
			source: "package manage\n\nfunc mutant(g contracts.Gateway) {\n\t_ = g.Menu(ctx, conv, \"\", \"Pick the route to keep\", nil)\n}\n",
			want:   "Pick the route to keep",
		},
		"RouteMenu prompt": {
			source: "package manage\n\nfunc mutant(g contracts.MenuRouter) {\n\t_, _ = g.RouteMenu(ctx, \"c\", \"\", \"Pick the route to keep\", \"r\", nil)\n}\n",
			want:   "Pick the route to keep",
		},
		"Choice label": {
			source: "package manage\n\nfunc mutant() []contracts.Choice {\n\treturn []contracts.Choice{{Label: \"Keep the old route\", Value: \"keep\"}}\n}\n",
			want:   "Keep the old route",
		},
	} {
		found := collectMutant(t, "manage", "mutant.go", mutant.source)
		if got := textsOf(found["manage"]); !slices.Contains(got, mutant.want) {
			t.Errorf("%s: %q not found in %q", name, mutant.want, got)
		}
	}
}

func TestWireValueIsExemptOnlyAsAStatusAssignment(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "tools/membench", "main.go", "package main\n\nfunc mark(rep *report) {\n\trep.Status = \"failed\"\n}\n")
	if got := textsOf(found["tools/membench"]); len(got) != 0 {
		t.Fatalf("a status assignment of a wire value is reported: %q", got)
	}
}

func TestWireValueWrittenToAStreamIsReported(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "tools/membench", "main.go", "package main\n\nfunc mark(stderr io.Writer) {\n\tfmt.Fprintln(os.Stderr, \"failed\")\n}\n")
	if got := textsOf(found["tools/membench"]); !slices.Equal(got, []string{"failed"}) {
		t.Fatalf("the wire value printed to a stream is exempt: %q", got)
	}
}

func TestSentinelTextInsideAFunctionIsReported(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "tools/membench", "config.go", "package main\n\nfunc parse() error {\n\treturn errors.New(\"membench: usage requested\")\n}\n")
	if got := textsOf(found["tools/membench"]); !slices.Equal(got, []string{"membench: usage requested"}) {
		t.Fatalf("the sentinel text returned from a function is exempt: %q", got)
	}
}

func TestPackageSentinelWithTheSameTextIsExempt(t *testing.T) {
	t.Parallel()
	found := collectMutant(t, "tools/membench", "config.go", "package main\n\nvar errUsageRequested = errors.New(\"membench: usage requested\")\n")
	if got := textsOf(found["tools/membench"]); len(got) != 0 {
		t.Fatalf("a package sentinel is reported: %q", got)
	}
}

func textsWithReason(why reason) []string {
	var texts []string
	for _, entry := range exemptions() {
		if entry.why == why {
			texts = append(texts, entry.directory+"/"+entry.file+": "+entry.text)
		}
	}
	slices.Sort(texts)
	return texts
}

func TestWireValueExemptionsAreFrozen(t *testing.T) {
	t.Parallel()
	want := []string{
		"tools/membench/main.go: failed",
		"tools/membench/report.go: interrupted",
		"tools/membench/report.go: partial",
	}
	if got := textsWithReason(wireValue); !slices.Equal(got, want) {
		t.Fatalf("wire value exemptions %q, want exactly %q", got, want)
	}
}

func TestInternalSentinelExemptionsAreFrozen(t *testing.T) {
	t.Parallel()
	want := []string{
		"tools/contextab/catalog.go: contextab locales",
		"tools/contextab/catalog.go: contextab: message key not declared",
		"tools/contextab/catalog.go: contextab: message params do not match the key",
		"tools/membench/alive_unix.go: malformed process stat",
		"tools/membench/catalog.go: membench locales",
		"tools/membench/catalog.go: membench: message key not declared",
		"tools/membench/catalog.go: membench: message params do not match the key",
		"tools/membench/config.go: membench: usage requested",
		"tools/membench/runner.go: membench: run canceled",
		"tools/membench/runner.go: membench: run output exceeds the cap",
		"tools/membench/runner.go: membench: spend ceiling reached",
	}
	if got := textsWithReason(internalSentinel); !slices.Equal(got, want) {
		t.Fatalf("internal sentinel exemptions %q, want exactly %q", got, want)
	}
}

func TestTechnicalWrapExemptionsAreFrozen(t *testing.T) {
	t.Parallel()
	want := []string{
		"plugins/terminal/tui/image_decode.go: decode image: %w",
		"plugins/terminal/tui/image_decode.go: encode png: %w",
		"plugins/terminal/tui/image_decode.go: read image header: %w",
		"plugins/terminal/tui/image_fetch.go: fetch %s: %w",
		"plugins/terminal/tui/image_fetch.go: image host %s %w",
		"plugins/terminal/tui/image_fetch.go: image url %q %w",
		"plugins/terminal/tui/image_fetch.go: image url scheme %q %w",
		"plugins/terminal/tui/image_fetch.go: parse image url: %w",
	}
	if got := textsWithReason(technicalWrap); !slices.Equal(got, want) {
		t.Fatalf("technical wrap exemptions %q, want exactly %q", got, want)
	}
}
