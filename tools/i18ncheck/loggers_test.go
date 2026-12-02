package main

import (
	"slices"
	"testing"
)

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
