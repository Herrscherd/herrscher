package main

import (
	"slices"
	"testing"
)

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
