package dayfiles

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestDayOfReadsTheDayAFileNameStandsFor(t *testing.T) {
	at := time.Date(2026, 12, 26, 15, 4, 0, 0, time.UTC)
	day, ok := DayOf(FileName(at))
	if !ok || !day.Equal(TruncDay(at)) {
		t.Fatalf("DayOf(FileName) = %v, %v; want the day of %v", day, ok, at)
	}
	if _, ok := DayOf("notes.txt"); ok {
		t.Fatal("DayOf accepted a name that is not a day file")
	}
}

func TestEncodeRefusesARecordLongerThanOneLine(t *testing.T) {
	_, err := Encode(strings.Repeat("x", MaxLine))
	if !errors.Is(err, ErrRecordTooLong) {
		t.Fatalf("Encode of a long record = %v, want ErrRecordTooLong", err)
	}
}

func TestDecodeSkipsMalformedLinesAndKeepsTheRest(t *testing.T) {
	file := strings.NewReader("\"one\"\nnot json\n\"two\"\n")
	got, _, err := Decode[string](file, "day.jsonl")
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if len(got) != 2 || got[0] != "one" || got[1] != "two" {
		t.Fatalf("Decode = %v, want the two readable values", got)
	}
}
