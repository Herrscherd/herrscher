package main

import (
	"slices"
	"testing"
)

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
