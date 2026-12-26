package fleet_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
)

func TestSplitCommandGroupsQuotedBlanksIntoOneWord(t *testing.T) {
	got, err := fleet.SplitCommand(`wake --name "build one" 'a b'`)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"wake", "--name", "build one", "a b"}; !slices.Equal(got, want) {
		t.Fatalf("SplitCommand = %q, want %q", got, want)
	}
}

func TestSplitCommandEscapesOneBlankOutsideQuotes(t *testing.T) {
	got, err := fleet.SplitCommand(`run a\ b`)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"run", "a b"}; !slices.Equal(got, want) {
		t.Fatalf("SplitCommand = %q, want %q", got, want)
	}
}

func TestSplitCommandKeepsABackslashInsideSingleQuotes(t *testing.T) {
	got, err := fleet.SplitCommand(`run 'a\b'`)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"run", `a\b`}; !slices.Equal(got, want) {
		t.Fatalf("SplitCommand = %q, want %q", got, want)
	}
}

func TestSplitCommandRefusesAnOpenQuoteOrATrailingBackslash(t *testing.T) {
	for _, text := range []string{`run "open`, `run 'open`, `run tail\`} {
		if _, err := fleet.SplitCommand(text); !errors.Is(err, fleet.ErrCommandQuote) {
			t.Fatalf("SplitCommand(%q) = %v, want %v", text, err, fleet.ErrCommandQuote)
		}
	}
}

func TestSplitCommandOfBlanksIsEmpty(t *testing.T) {
	got, err := fleet.SplitCommand("   ")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("SplitCommand = %q, want no word", got)
	}
}
