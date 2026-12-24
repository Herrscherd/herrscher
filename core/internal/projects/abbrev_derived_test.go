package projects_test

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestDerivedAbbrevFollowsTheFirstLetterWithTheConsonantAfterAVowel(t *testing.T) {
	for name, want := range map[string]string{
		"herrscher":    "HR",
		"neublox":      "NB",
		"vogt":         "VG",
		"karamon":      "KR",
		"enderbot":     "EN",
		"neublox-desk": "ND",
		"my_app":       "MA",
		"aa":           "AA",
		"x":            "X",
		"42":           "",
		"élan":         "LN",
		"\u212Aarma":   "AR",
		"VOGT":         "VG",
	} {
		got := projects.DerivedAbbrev(name).String()
		if got != want {
			t.Fatalf("DerivedAbbrev(%q) = %q, want %q", name, got, want)
		}
		if _, err := projects.ParseAbbrev(got); got != "" && err != nil {
			t.Fatalf("DerivedAbbrev(%q) = %q, which ParseAbbrev refuses: %v", name, got, err)
		}
	}
}

func TestShownAbbrevKeepsTheOneTheProjectWasGiven(t *testing.T) {
	given, err := projects.ParseAbbrev("km")
	if err != nil {
		t.Fatal(err)
	}
	if got := (&projects.Project{Name: "karamon", Abbrev: given}).ShownAbbrev().String(); got != "KM" {
		t.Fatalf("ShownAbbrev = %q, want the given KM", got)
	}
	if got := (&projects.Project{Name: "karamon"}).ShownAbbrev().String(); got != "KR" {
		t.Fatalf("ShownAbbrev = %q, want the derived KR", got)
	}
}

func TestShownAbbrevIsEmptyForANameWithoutASCIILetters(t *testing.T) {
	if got := (&projects.Project{Name: "42"}).ShownAbbrev().String(); got != "" {
		t.Fatalf("ShownAbbrev = %q, want none", got)
	}
}
