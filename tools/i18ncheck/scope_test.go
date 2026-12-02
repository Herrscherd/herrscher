package main

import (
	"slices"
	"testing"
)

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
