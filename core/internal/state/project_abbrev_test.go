package state

import (
	"errors"
	"testing"
)

func TestParseAbbrevRefusesEverythingButOneToThreeUppercaseLetters(t *testing.T) {
	for _, bad := range []string{"", "hr", "Hr", "HRX1", "HRXY", "H R", "H-", "É"} {
		if _, err := ParseAbbrev(bad); !errors.Is(err, ErrAbbrevInvalid) {
			t.Fatalf("ParseAbbrev(%q) = %v, want ErrAbbrevInvalid", bad, err)
		}
	}
}

func TestParseAbbrevKeepsTheValue(t *testing.T) {
	got, err := ParseAbbrev("VG")
	if err != nil || got != "VG" {
		t.Fatalf("ParseAbbrev(VG) = %q, %v", got, err)
	}
}
