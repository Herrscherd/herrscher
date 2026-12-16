package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionTitleKeyIsWrittenOnlyWhenSet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if err := st.AddSessionInSlot(Session{Name: "alpha"}, nil); err != nil {
		t.Fatalf("AddSessionInSlot: %v", err)
	}
	if _, has := sessionKeysOnDisk(t, path, "alpha")["title"]; has {
		t.Fatal("state file holds a title key for a session without a title, want the key absent")
	}
	title, err := ParseSessionTitle("Refacto auth")
	if err != nil {
		t.Fatalf("ParseSessionTitle: %v", err)
	}
	if _, err := st.SetSessionTitle("alpha", title); err != nil {
		t.Fatalf("SetSessionTitle: %v", err)
	}
	if _, has := sessionKeysOnDisk(t, path, "alpha")["title"]; !has {
		t.Fatal("state file has no title key after the session was titled, want it present")
	}
}

func sessionKeysOnDisk(t *testing.T, path, name string) map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var file struct {
		Sessions []map[string]json.RawMessage `json:"sessions"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("Unmarshal state file: %v", err)
	}
	for _, sess := range file.Sessions {
		if string(sess["name"]) == `"`+name+`"` {
			return sess
		}
	}
	t.Fatalf("state file has no session %q", name)
	return nil
}

func TestParseSessionTitleValidatesTheTitle(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "empty clears", raw: "", want: ""},
		{name: "blank clears", raw: "   ", want: ""},
		{name: "trimmed", raw: "  Refacto auth  ", want: "Refacto auth"},
		{name: "exactly the limit", raw: strings.Repeat("a", MaxSessionTitleRunes), want: strings.Repeat("a", MaxSessionTitleRunes)},
		{name: "limit counts runes not bytes", raw: strings.Repeat("é", MaxSessionTitleRunes), want: strings.Repeat("é", MaxSessionTitleRunes)},
		{name: "one rune over the limit", raw: strings.Repeat("a", MaxSessionTitleRunes+1), wantErr: true},
		{name: "line feed", raw: "a\nb", wantErr: true},
		{name: "carriage return", raw: "a\rb", wantErr: true},
		{name: "tab", raw: "a\tb", wantErr: true},
		{name: "nul", raw: "a\x00b", wantErr: true},
		{name: "bidi override", raw: "a\u202eb", wantErr: true},
		{name: "zero width space", raw: "a\u200bb", wantErr: true},
		{name: "line separator", raw: "a\u2028b", wantErr: true},
		{name: "byte order mark", raw: "a\ufeffb", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseSessionTitle(tc.raw)
			if tc.wantErr {
				if !errors.Is(err, ErrSessionTitle) {
					t.Fatalf("ParseSessionTitle(%q) error = %v, want ErrSessionTitle", tc.raw, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseSessionTitle(%q) error = %v", tc.raw, err)
			}
			if got.String() != tc.want {
				t.Fatalf("ParseSessionTitle(%q) = %q, want %q", tc.raw, got.String(), tc.want)
			}
		})
	}
}
