package state

import "testing"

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
	} {
		if got := DerivedAbbrev(name).String(); got != want {
			t.Fatalf("DerivedAbbrev(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestShownAbbrevKeepsTheOneTheProjectWasGiven(t *testing.T) {
	given, err := ParseAbbrev("km")
	if err != nil {
		t.Fatal(err)
	}
	if got := (Project{Name: "karamon", Abbrev: given}).ShownAbbrev().String(); got != "KM" {
		t.Fatalf("ShownAbbrev = %q, want the given KM", got)
	}
	if got := (Project{Name: "karamon"}).ShownAbbrev().String(); got != "KR" {
		t.Fatalf("ShownAbbrev = %q, want the derived KR", got)
	}
}
