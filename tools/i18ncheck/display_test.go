package main

import (
	"slices"
	"testing"
)

func TestBuilderStringReachingDisplayIsReported(t *testing.T) {
	t.Parallel()
	shown := collectMutant(t, "manage", "mutant.go", "package manage\n\nfunc mutant() {\n\tvar text strings.Builder\n\ttext.WriteString(\"The run failed\")\n\tos.Stderr.WriteString(text.String())\n}\n")
	if got := textsOf(shown["manage"]); !slices.Equal(got, []string{"The run failed"}) {
		t.Fatalf("the text of a builder printed through String() was not reported: got %q", got)
	}
	modelText := collectMutant(t, "core/internal/session/lifecycle", "handoff.go", "package lifecycle\n\nfunc show() {\n\tvar text strings.Builder\n\tfmt.Fprintf(&text, \"(%d earlier turns elided)\\n\", 3)\n\tos.Stderr.WriteString(text.String())\n}\n")
	if got := textsOf(modelText["core/internal/session/lifecycle"]); !slices.Equal(got, []string{"(%d earlier turns elided)\n"}) {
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
