package state

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestParseAbbrevRefusesEverythingButOneToThreeASCIILetters(t *testing.T) {
	for _, bad := range []string{"", "HRXY", "H R", "H-", "É", "h1", "ÉT", "1"} {
		if _, err := ParseAbbrev(bad); !errors.Is(err, ErrAbbrevInvalid) {
			t.Fatalf("ParseAbbrev(%q) = %v, want ErrAbbrevInvalid", bad, err)
		}
	}
}

func TestParseAbbrevUppercasesTheValue(t *testing.T) {
	for good, want := range map[string]string{"VG": "VG", "hr": "HR", "Nb": "NB"} {
		got, err := ParseAbbrev(good)
		if err != nil || got.String() != want {
			t.Fatalf("ParseAbbrev(%q) = %q, %v, want %q", good, got.String(), err, want)
		}
	}
}

func TestAbbrevIsAbsentFromTheJSONWhenNoneIsSet(t *testing.T) {
	raw, err := json.Marshal(Project{Name: "herrscher"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "abbrev") {
		t.Fatalf("project without abbreviation = %s, want no abbrev key", raw)
	}
}

func TestAbbrevRoundTripsAsAStringThroughTheJSON(t *testing.T) {
	abbrev, err := ParseAbbrev("hr")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(Project{Name: "herrscher", Abbrev: abbrev})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"abbrev":"HR"`) {
		t.Fatalf("project JSON = %s, want the abbreviation as a string", raw)
	}
	var decoded Project
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Abbrev.String() != "HR" {
		t.Fatalf("decoded abbrev = %q, want HR", decoded.Abbrev.String())
	}
}

func TestAbbrevRefusesAMalformedValueOnLoad(t *testing.T) {
	var project Project
	if err := json.Unmarshal([]byte(`{"name":"herrscher","abbrev":"HRXY"}`), &project); !errors.Is(err, ErrAbbrevInvalid) {
		t.Fatalf("load of a four-letter abbreviation = %v, want ErrAbbrevInvalid", err)
	}
}
