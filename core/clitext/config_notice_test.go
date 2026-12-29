package clitext

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func isolateConfig(t *testing.T, body string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LANG", "en_US.UTF-8")
	t.Setenv(i18n.OperatorLanguageEnv, "")
	state := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", state)
	if err := os.WriteFile(filepath.Join(state, "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func captureStderr(t *testing.T, run func()) string {
	t.Helper()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stderr
	os.Stderr = write
	run()
	os.Stderr = saved
	if err = write.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(read)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestClientLanguageLeavesAnIgnoredConfigValueToTheDaemonWarning(t *testing.T) {
	isolateConfig(t, `{"contextDelta": {"enabled": "yes"}, "language": "fr"}`)
	var lang string
	out := captureStderr(t, func() { lang = ClientLanguage().String() })
	if out != "" {
		t.Fatalf("stderr = %q, want nothing: the daemon warns once at startup", out)
	}
	if lang != "fr" {
		t.Fatalf("language = %q, want the language beside the ignored switch read", lang)
	}
}
