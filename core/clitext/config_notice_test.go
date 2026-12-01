package clitext

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/language"
)

func isolateConfig(t *testing.T, body string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LANG", "en_US.UTF-8")
	t.Setenv(language.EnvVar, "")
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

func TestClientLanguageReportsAnInvalidContextDeltaOnce(t *testing.T) {
	isolateConfig(t, `{"contextDelta": {"enabled": "yes"}}`)
	out := captureStderr(t, func() {
		ClientLanguage()
		ClientLanguage()
	})
	if lines := strings.Count(out, "\n"); lines != 1 {
		t.Fatalf("stderr = %q, want one notice line", out)
	}
	for _, fragment := range []string{"contextDelta.enabled", `not "yes"`, "config.json"} {
		if !strings.Contains(out, fragment) {
			t.Fatalf("stderr = %q, want it to name %q", out, fragment)
		}
	}
}

func TestClientLanguageStaysQuietForAValidContextDelta(t *testing.T) {
	isolateConfig(t, `{"contextDelta": {"enabled": true}}`)
	if out := captureStderr(t, func() { ClientLanguage() }); out != "" {
		t.Fatalf("stderr = %q, want nothing for a valid config", out)
	}
}

func TestConfigSwitchTextRendersInEachLanguage(t *testing.T) {
	err := config.SwitchValueError{Key: config.ContextDeltaKey, Source: config.ContextDeltaFromConfig, Raw: `"yes"`}
	cases := map[string]struct {
		lang i18n.Language
		want string
	}{
		"en": {i18n.English, `contextDelta.enabled takes true or false, not "yes"`},
		"fr": {i18n.French, `contextDelta.enabled accepte true ou false, pas "yes"`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			text, ok := ConfigSwitchText(NewMessages(), tc.lang, err)
			if !ok || !strings.Contains(text, tc.want) {
				t.Fatalf("text = %q (ok %v), want it to contain %q", text, ok, tc.want)
			}
		})
	}
}

func TestConfigSwitchValueTextOmitsTheConfigPath(t *testing.T) {
	err := config.SwitchValueError{Key: config.ContextDeltaKey, Source: config.ContextDeltaFromConfig, Raw: `"yes"`}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		text, ok := ConfigSwitchValueText(NewMessages(), lang, err)
		if !ok || !strings.Contains(text, `"yes"`) || !strings.Contains(text, "contextDelta.enabled") {
			t.Fatalf("%v: text = %q (ok %v), want the key and the value", lang, text, ok)
		}
		if strings.Contains(text, config.DefaultPath()) {
			t.Fatalf("%v: text = %q, must not name the config path", lang, text)
		}
	}
}

func TestConfigSwitchValueTextIgnoresOtherErrors(t *testing.T) {
	if _, ok := ConfigSwitchValueText(NewMessages(), i18n.English, errors.New("boom")); ok {
		t.Fatal("an unrelated error must not render as a contextDelta notice")
	}
}

func TestConfigSwitchTextIgnoresOtherErrors(t *testing.T) {
	if _, ok := ConfigSwitchText(NewMessages(), i18n.English, errors.New("boom")); ok {
		t.Fatal("an unrelated error must not render as a contextDelta notice")
	}
}

func TestReportConfigErrorWritesOncePerFile(t *testing.T) {
	err := config.SwitchValueError{Key: config.ContextDeltaKey, Source: config.ContextDeltaFromConfig, Raw: `"yes"`}
	first, second, unrelated := createNoticeFile(t), createNoticeFile(t), createNoticeFile(t)
	ReportConfigError(first, err)
	ReportConfigError(first, err)
	ReportConfigError(second, err)
	ReportConfigError(unrelated, errors.New("boom"))
	if got := fileText(t, first); strings.Count(got, "\n") != 1 {
		t.Fatalf("first = %q, want one line", got)
	}
	if got := fileText(t, second); strings.Count(got, "\n") != 1 {
		t.Fatalf("second = %q, want one line", got)
	}
	if got := fileText(t, unrelated); got != "" {
		t.Fatalf("unrelated = %q, want nothing", got)
	}
}

func TestReportConfigErrorWritesToEveryNonFileWriter(t *testing.T) {
	err := config.SwitchValueError{Key: config.ContextDeltaKey, Source: config.ContextDeltaFromConfig, Raw: `"yes"`}
	var buf bytes.Buffer
	ReportConfigError(&buf, err)
	ReportConfigError(&buf, err)
	if got := strings.Count(buf.String(), "\n"); got != 2 {
		t.Fatalf("buffer = %q, want a line per call", buf.String())
	}
}

func createNoticeFile(t *testing.T) *os.File {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "notice"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	})
	return file
}

func fileText(t *testing.T, file *os.File) string {
	t.Helper()
	out, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestReportConfigErrorIgnoresANilWriter(_ *testing.T) {
	err := config.SwitchValueError{Key: config.ContextDeltaKey, Source: config.ContextDeltaFromConfig, Raw: `"yes"`}
	ReportConfigError(nil, err)
}
