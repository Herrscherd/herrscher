package main

import (
	"errors"
	"go/token"
	"slices"
	"testing"
)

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
