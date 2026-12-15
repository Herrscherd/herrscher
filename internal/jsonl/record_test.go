package jsonl

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestAsRecordRefusesWhatIsNotOneLineOfJSON(t *testing.T) {
	for _, line := range []string{`{"torn"`, "", "\n"} {
		if _, err := AsRecord([]byte(line)); !errors.Is(err, ErrRecordInvalid) {
			t.Fatalf("AsRecord(%q) = %v, want ErrRecordInvalid", line, err)
		}
	}
}

func TestAsRecordRefusesARecordThatSpansSeveralLines(t *testing.T) {
	for _, line := range []string{"{\"a\":\n1}", "{\"a\":1}\r", "{\"a\":1}\n\n", "{\"a\":1}\r\n"} {
		got, err := AsRecord([]byte(line))
		if !errors.Is(err, ErrRecordMultiline) {
			t.Fatalf("AsRecord(%q) = %q, %v, want ErrRecordMultiline", line, got, err)
		}
	}
}

func TestAsRecordRefusesALineOneByteOverTheLimit(t *testing.T) {
	line := []byte(`"` + strings.Repeat("a", MaxRecordLine-2) + `"`)
	if _, err := AsRecord(line); !errors.Is(err, ErrRecordTooLarge) {
		t.Fatalf("AsRecord = %v, want ErrRecordTooLarge", err)
	}
}

func TestAsRecordEndsTheRecordWithOneNewline(t *testing.T) {
	got, err := AsRecord([]byte(`{"a":1}` + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "{\"a\":1}\n" {
		t.Fatalf("AsRecord = %q, want one terminated line", got)
	}
}

func TestScanRecordsKeepsValidRecordsAndCountsLinesTooLong(t *testing.T) {
	source := `{"a":1}` + "\n" + `{"torn"` + "\n" + strings.Repeat("x", MaxRecordLine) + "\n" + `{"b":2}` + "\n"
	var data []string
	skipped := 0
	err := ScanRecords(strings.NewReader(source), func(record Record) bool {
		if record.TooLong {
			skipped++
		} else {
			data = append(data, string(record.Data))
		}
		return false
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{`{"a":1}`, `{"b":2}`}; !slices.Equal(data, want) {
		t.Fatalf("records = %q, want %q", data, want)
	}
	if skipped != 1 {
		t.Fatalf("skipped = %d, want 1", skipped)
	}
}

func TestScanRecordsStopsWhenVisitReturnsTrue(t *testing.T) {
	visited := 0
	err := ScanRecords(strings.NewReader("{\"a\":1}\n{\"b\":2}\n"), func(Record) bool {
		visited++
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if visited != 1 {
		t.Fatalf("visited %d records, want 1", visited)
	}
}
