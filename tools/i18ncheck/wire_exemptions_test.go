package main

import (
	"slices"
	"testing"
)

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
		"core/host/fleet_notices.go: host was removed or replaced while it was probed",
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
