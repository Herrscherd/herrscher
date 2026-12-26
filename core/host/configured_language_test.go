package host

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheConfiguredLanguageIsReadFromTheConfigFile(t *testing.T) {
	cases := []struct {
		name   string
		config string
		want   string
	}{
		{name: "french", config: `{"language":"fr"}`, want: "fr"},
		{name: "unset", config: `{}`, want: "auto"},
		{name: "unsupported", config: `{"language":"de"}`, want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tc.config), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := Options{ConfigPath: path}.configuredLanguage()()
			if err != nil {
				t.Fatalf("configured language: %v", err)
			}
			if got != tc.want {
				t.Fatalf("configured language = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAnUnreadableConfigHasNoConfiguredLanguage(t *testing.T) {
	broken := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(broken, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Options{ConfigPath: broken}.configuredLanguage()()
	if err == nil {
		t.Fatalf("configured language of an unreadable config = %q, want an error", got)
	}
	if got != "" {
		t.Fatalf("configured language = %q, want none", got)
	}
}
