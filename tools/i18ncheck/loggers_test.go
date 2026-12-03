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
		"package logger is back after an if whose init declares the name": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant() {\n\tif logger := 1; true {\n\t}\n\tlogger.Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"package logger is back after a for whose init declares the name": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant() {\n\tfor logger := 1; false; {\n\t}\n\tlogger.Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"package logger is back after a switch whose init declares the name": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant() {\n\tswitch logger := 1; true {\n\t}\n\tlogger.Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"package logger is back after a case that declares the name": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant() {\n\tswitch 0 {\n\tcase 1:\n\t\tlogger := 1\n\t\t_ = logger\n\t}\n\tlogger.Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"package logger is seen by a sibling case that the declaring case does not reach": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant() {\n\tswitch 0 {\n\tcase 1:\n\t\tlogger := 1\n\t\t_ = logger\n\tcase 2:\n\t\tlogger.Output(2, \"The run failed\")\n\t}\n}\n",
			want:   []string{"The run failed"},
		},
		"package logger is seen by a sibling select clause that the declaring clause does not reach": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant(ch chan int) {\n\tselect {\n\tcase logger := <-ch:\n\t\t_ = logger\n\tcase <-ch:\n\t\tlogger.Output(2, \"The run failed\")\n\t}\n}\n",
			want:   []string{"The run failed"},
		},
		"package logger is back after a select clause that declares the name": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant(ch chan int) {\n\tselect {\n\tcase logger := <-ch:\n\t\t_ = logger\n\t}\n\tlogger.Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"package logger is back after a type switch that declares the name": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant(v any) {\n\tswitch logger := v.(type) {\n\tcase int:\n\t\t_ = logger\n\t}\n\tlogger.Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"package logger is back after a range that declares the name": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant(items []int) {\n\tfor logger := range items {\n\t\t_ = logger\n\t}\n\tlogger.Output(2, \"The run failed\")\n}\n",
			want:   []string{"The run failed"},
		},
		"else branch sees the name declared by the if init": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant(ok bool) {\n\tif logger := 1; ok {\n\t} else {\n\t\tlogger.Output(2, \"The run failed\")\n\t}\n}\n",
			want:   nil,
		},
		"package variable assigned in an if reaches a panic after it": {
			source: "package manage\n\nvar failure string\n\nfunc mutant(ok bool) {\n\tif !ok {\n\t\tfailure = \"The run failed\"\n\t}\n\tpanic(failure)\n}\n",
			want:   []string{"The run failed"},
		},
		"package variable assigned in a closure reaches a panic after the call": {
			source: "package manage\n\nvar failure string\n\nfunc mutant() {\n\tset := func() {\n\t\tfailure = \"The run failed\"\n\t}\n\tset()\n\tpanic(failure)\n}\n",
			want:   []string{"The run failed"},
		},
		"parameter falls back to a package constant of the same name": {
			source: "package manage\n\nconst refused = \"The run failed\"\n\nfunc mutant(refused string) {\n\tpanic(refused)\n}\n",
			want:   []string{"The run failed"},
		},
		"package variable keeps its initial value when an if assigns another text": {
			source: "package manage\n\nvar failure = \"The run failed\"\n\nfunc mutant(ok bool) {\n\tif !ok {\n\t\tfailure = \"The run was cancelled\"\n\t}\n\tpanic(failure)\n}\n",
			want:   []string{"The run failed", "The run was cancelled"},
		},
		"parameter assigned in an if keeps the package constant of the same name": {
			source: "package manage\n\nvar failure = \"The run failed\"\n\nfunc mutant(failure string, ok bool) {\n\tif ok {\n\t\tfailure = \"The run was cancelled\"\n\t}\n\tpanic(failure)\n}\n",
			want:   []string{"The run failed", "The run was cancelled"},
		},
		"unassigned named result does not take the package constant of the same name": {
			source: "package manage\n\nvar failure = \"The run failed\"\n\nfunc mutant() (failure string) {\n\tpanic(failure)\n}\n",
			want:   nil,
		},
		"named result assigned in an if reports only the assigned text": {
			source: "package manage\n\nvar failure = \"The run failed\"\n\nfunc mutant(ok bool) (failure string) {\n\tif ok {\n\t\tfailure = \"The run was cancelled\"\n\t}\n\tpanic(failure)\n}\n",
			want:   []string{"The run was cancelled"},
		},
		"top-level := of a parameter assigns it and keeps the package constant": {
			source: "package manage\n\nvar failure = \"The run failed\"\n\nfunc mutant(failure string, ok bool) {\n\tfailure, stopped := \"The run was stopped\", ok\n\t_ = stopped\n\tpanic(failure)\n}\n",
			want:   []string{"The run failed", "The run was stopped"},
		},
		"top-level := from a call reassigns the parameter and keeps the package constant": {
			source: "package manage\n\nvar failure = \"The run failed\"\n\nfunc fetch() (string, error) {\n\treturn read()\n}\n\nfunc mutant(failure string) {\n\tfailure, err := fetch()\n\t_ = err\n\tpanic(failure)\n}\n",
			want:   []string{"The run failed"},
		},
		"top-level := of a named result accumulates with its assignments, without the package constant": {
			source: "package manage\n\nvar failure = \"The run failed\"\n\nfunc mutant(ok bool) (failure string) {\n\tfailure = \"The run was cancelled\"\n\tfailure, stopped := \"The run was stopped\", ok\n\t_ = stopped\n\tpanic(failure)\n}\n",
			want:   []string{"The run was cancelled", "The run was stopped"},
		},
		":= in a nested if hides the parameter and the package constant": {
			source: "package manage\n\nvar failure = \"The run failed\"\n\nfunc mutant(failure string, ok bool) {\n\tif ok {\n\t\tfailure, stopped := \"The run was stopped\", ok\n\t\t_ = stopped\n\t\tpanic(failure)\n\t}\n}\n",
			want:   []string{"The run was stopped"},
		},
		"local declared with := hides the package constant of the same name": {
			source: "package manage\n\nvar failure = \"The run failed\"\n\nfunc mutant(ok bool) {\n\tfailure := \"The run was cancelled\"\n\tif ok {\n\t\tfailure = \"The run was stopped\"\n\t}\n\tpanic(failure)\n}\n",
			want:   []string{"The run was cancelled", "The run was stopped"},
		},
		"a use before a local of the same name in its block does not see the package logger": {
			source: "package manage\n\nvar logger = log.New(os.Stderr, \"\", 0)\n\nfunc mutant() {\n\tlogger.Output(2, \"The run failed\")\n\tlogger := report{}\n\t_ = logger\n}\n",
			want:   nil,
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
