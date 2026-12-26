package forge_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/forge"
)

func TestParseAxesReadsOnlyTheAxesGiven(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []forge.AxisRemarks
	}{
		{"empty list names no axis", "", nil},
		{"an axis left out is not counted as zero", "bugs=1", []forge.AxisRemarks{{Axis: forge.AxisBugs, Remarks: 1}}},
		{"axes come back in the reading order whatever the order given", "docs=0,quality=2,ci=3", []forge.AxisRemarks{
			{Axis: forge.AxisCI, Remarks: 3}, {Axis: forge.AxisQuality, Remarks: 2}, {Axis: forge.AxisDocs, Remarks: 0},
		}},
		{"spaces around words are ignored", " bugs = 4 , security=0 ", []forge.AxisRemarks{
			{Axis: forge.AxisSecurity, Remarks: 0}, {Axis: forge.AxisBugs, Remarks: 4},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := forge.ParseAxes(tc.text)
			if err != nil {
				t.Fatalf("ParseAxes(%q) error = %v", tc.text, err)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("ParseAxes(%q) = %+v, want %+v", tc.text, got, tc.want)
			}
		})
	}
}

func TestParseAxesRefusesWhatItCannotRead(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		cause error
		word  string
	}{
		{"a word outside the eight axes", "style=1", forge.ErrAxisUnknown, "style"},
		{"a count that is not a whole number", "bugs=many", forge.ErrAxisInvalid, "bugs=many"},
		{"a negative count", "bugs=-1", forge.ErrAxisInvalid, "bugs=-1"},
		{"an axis given twice", "bugs=1,bugs=2", forge.ErrAxisInvalid, "bugs=2"},
		{"a part without a count", "bugs", forge.ErrAxisInvalid, "bugs"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := forge.ParseAxes(tc.text)
			if !errors.Is(err, tc.cause) {
				t.Fatalf("ParseAxes(%q) error = %v, want %v", tc.text, err, tc.cause)
			}
			var malformed *forge.AxisError
			if !errors.As(err, &malformed) || malformed.Word != tc.word {
				t.Fatalf("ParseAxes(%q) names %+v, want word %q", tc.text, malformed, tc.word)
			}
		})
	}
}

func TestTotalRemarksSumsEveryAxis(t *testing.T) {
	axes := []forge.AxisRemarks{{Axis: forge.AxisBugs, Remarks: 2}, {Axis: forge.AxisDocs, Remarks: 5}}
	if got := forge.TotalRemarks(axes); got != 7 {
		t.Fatalf("TotalRemarks = %d, want 7", got)
	}
}
