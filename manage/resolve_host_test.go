package manage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestResolveHost(t *testing.T) {
	checkout := hostDir(t, "example.test/acme/beta")
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	configPath := filepath.Join(stateDir, "config.json")

	cases := []struct {
		name     string
		explicit string
		cwd      string
		config   string
		want     string
		wantErr  error
	}{
		{name: "explicit host wins", explicit: checkout, cwd: t.TempDir(), config: `{}`, want: checkout},
		{name: "explicit host without plugins.go is refused", explicit: t.TempDir(), cwd: t.TempDir(), config: `{}`, wantErr: errNoHostModule},
		{name: "current directory", cwd: checkout, config: `{}`, want: "."},
		{name: "configured source when nothing else matches", cwd: t.TempDir(), config: `{"source": "` + checkout + `"}`, want: checkout},
		{name: "configured source that holds no plugins.go", cwd: t.TempDir(), config: `{"source": "` + t.TempDir() + `"}`, wantErr: errNoHostModule},
		{name: "no host anywhere", cwd: t.TempDir(), config: `{}`, wantErr: errNoHostModule},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(configPath, []byte(tc.config), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Chdir(tc.cwd)
			got, err := resolveHost(clitext.NewMessages(), tc.explicit)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("resolveHost = %q, want %q", got, tc.want)
			}
		})
	}
}
