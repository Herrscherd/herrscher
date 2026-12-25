package envfile_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/envfile"
)

func fileHolding(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "herrscher.env")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func documentAt(t *testing.T, path string) envfile.Document {
	t.Helper()
	doc, err := envfile.Read(path)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return doc
}

func textAfter(t *testing.T, text string, edit func(*envfile.Document) error) string {
	t.Helper()
	path := fileHolding(t, text)
	doc := documentAt(t, path)
	if err := edit(&doc); err != nil {
		t.Fatalf("edit: %v", err)
	}
	if err := doc.Write(path); err != nil {
		t.Fatalf("Write: %v", err)
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestParseLineReadsWhatTheDaemonApplies(t *testing.T) {
	cases := map[string]envfile.Entry{
		"A=1":                {Key: "A", Value: "1"},
		"  export A = 1  ":   {Key: "A", Value: "1"},
		"export\tA=1":        {Key: "A", Value: "1"},
		`A="a # b"`:          {Key: "A", Value: "a # b"},
		"A='it holds \"q\"'": {Key: "A", Value: `it holds "q"`},
		"A=":                 {Key: "A"},
		"exported=1":         {Key: "exported", Value: "1"},
		"A=b=c":              {Key: "A", Value: "b=c"},
	}
	for raw, want := range cases {
		if got, sets := envfile.ParseLine(raw); !sets || got != want {
			t.Fatalf("ParseLine(%q) = %+v, %v, want %+v", raw, got, sets, want)
		}
	}
	for _, raw := range []string{"", "   ", "# A=1", "no equal sign", "=1"} {
		if got, sets := envfile.ParseLine(raw); sets || got != (envfile.Entry{}) {
			t.Fatalf("ParseLine(%q) = %+v, %v, want no variable", raw, got, sets)
		}
	}
}

func TestSetKeepsTheOtherLinesAndDropsTheLaterDuplicates(t *testing.T) {
	got := textAfter(t, "# kept\nA=1\n\nB=2\nA=3\n", func(doc *envfile.Document) error { return doc.Set("A", "4") })
	if want := "# kept\nA=4\n\nB=2\n"; got != want {
		t.Fatalf("the file holds %q, want %q", got, want)
	}
}

func TestSetReadsBackTheValueItWasGiven(t *testing.T) {
	for _, value := range []string{"plain", "with space", "a#b", "$HOME", "it's", `say "hi"`, `back\slash`, ""} {
		path := filepath.Join(t.TempDir(), "herrscher.env")
		doc := documentAt(t, path)
		if err := doc.Set("A", value); err != nil {
			t.Fatalf("Set(%q): %v", value, err)
		}
		if err := doc.Write(path); err != nil {
			t.Fatal(err)
		}
		written := documentAt(t, path)
		if entries := written.Entries(); !slices.Equal(entries, []envfile.Entry{{Key: "A", Value: value}}) {
			t.Fatalf("after Set(%q) the file reads %+v", value, entries)
		}
	}
}

func TestSetRefusesWhatOneLineCannotCarry(t *testing.T) {
	const key, framing = "HERRSCHER_OWNER_ID", 3
	longest := strings.Repeat("x", envfile.LineMax-len(key)-framing-1)
	cases := []struct {
		key, value string
		want       error
	}{
		{key, longest, nil},
		{key, longest + "x", envfile.ErrValueTooLong},
		{key, "first\nsecond", envfile.ErrValue},
		{key, "a\x00b", envfile.ErrValue},
		{key, `it's "both"`, envfile.ErrQuote},
		{"4TH", "1", envfile.ErrKey},
		{"A B", "1", envfile.ErrKey},
	}
	for _, tc := range cases {
		var doc envfile.Document
		if err := doc.Set(tc.key, tc.value); !errors.Is(err, tc.want) {
			t.Fatalf("Set(%q, %d bytes) = %v, want %v", tc.key, len(tc.value), err, tc.want)
		}
		if held := len(doc.Entries()); (tc.want == nil) != (held == 1) {
			t.Fatalf("after Set(%q, %d bytes) the document holds %d variables", tc.key, len(tc.value), held)
		}
	}
}

func TestUnsetRemovesEveryLineOfTheKey(t *testing.T) {
	var removed, again bool
	got := textAfter(t, "A=1\nB=2\nexport A=3\n", func(doc *envfile.Document) error {
		removed, again = doc.Unset("A"), doc.Unset("A")
		return nil
	})
	if got != "B=2\n" || !removed || again {
		t.Fatalf("the file holds %q, Unset = %v then %v, want B alone, true then false", got, removed, again)
	}
}

func TestValueIsTheFirstLineOfTheKey(t *testing.T) {
	doc := documentAt(t, fileHolding(t, "A=1\nA=2\n"))
	if got, absent := doc.Value("A"), doc.Value("B"); got != "1" || absent != "" {
		t.Fatalf("Value = %q and %q, want the applied one and nothing", got, absent)
	}
}

func TestWriteIsPrivateAndPassesAStrayStagingName(t *testing.T) {
	path := fileHolding(t, "A=1\n")
	doc := documentAt(t, path)
	if err := doc.Set("B", "2"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := doc.Write(path); err != nil {
		t.Fatalf("write blocked by a stray staging name: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("env file mode = %v, want 0600", info.Mode().Perm())
	}
	if entries := documentAt(t, path); len(entries.Entries()) != 2 {
		t.Fatalf("the file reads %+v, want A and B", entries.Entries())
	}
}
