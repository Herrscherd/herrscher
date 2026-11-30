package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
)

func TestAPromptWindowOnAnUnusableStateLockReportsTheLockInsteadOfDialingADaemon(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	if err := os.Mkdir(host.StateLockPath(host.DefaultStatePath()), 0o700); err != nil {
		t.Fatal(err)
	}
	err := runPromptWindow(t.Context(), testRuntime(t), clitext.NewMessages(), host.NewMessages(), "task", "hello")
	if err == nil || host.IsDaemonNotRunning(err) || strings.Contains(err.Error(), "herrscher-command-") {
		t.Fatalf("runPromptWindow on a directory lock = %v, want the lock error", err)
	}
	if !strings.Contains(err.Error(), host.StateLockPath(host.DefaultStatePath())) {
		t.Fatalf("runPromptWindow on a directory lock = %v, want the lock path named", err)
	}
}

func TestADaemonDownNoticeWithoutARecordedIDNamesNoSocket(t *testing.T) {
	layout := testRuntime(t)
	for name, socketText := range map[string]func(*clitext.Messages, i18n.Language, string) (string, error){"health": daemonDownText, "usage": usageDaemonDownText} {
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			text, err := daemonDownNotice(clitext.NewMessages(), lang, layout, servedInstance{}, socketText)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(text, "herrscher-command-") || !strings.Contains(text, "herrscher serve") {
				t.Errorf("%s %s notice without an id = %q, want no socket path", name, lang, text)
			}
		}
	}
}

func TestADaemonDownNoticeOnAnUnreadableStateNamesTheStateInsteadOfAMissingID(t *testing.T) {
	layout := testRuntime(t)
	cases := map[string]struct {
		body string
		mode os.FileMode
		want string
	}{
		"corrupt":    {body: `{"format": `, mode: 0o600, want: "cannot read the state"},
		"newer":      {body: `{"format": 9, "sessions": []}`, mode: 0o600, want: "format 9"},
		"unreadable": {body: `{"format": 1, "instanceID": "work", "sessions": []}`, mode: 0o000, want: "permission denied"},
	}
	for name, tc := range cases {
		if tc.mode == 0o000 && os.Geteuid() == 0 {
			continue
		}
		statePath := filepath.Join(t.TempDir(), "state.json")
		if err := os.WriteFile(statePath, []byte(tc.body), tc.mode); err != nil {
			t.Fatal(err)
		}
		served := readServedInstance(statePath)
		if served.unreadable == nil {
			t.Fatalf("%s state read as instance %q, want it reported unreadable", name, served.id)
		}
		english := downNotice(t, i18n.English, layout, served)
		if english == unnamedNotice(t) || !strings.Contains(english, statePath) || !strings.Contains(english, tc.want) {
			t.Errorf("%s state notice = %q, want %q and the state path", name, english, tc.want)
		}
		if french := downNotice(t, i18n.French, layout, served); french == english || !strings.Contains(french, statePath) {
			t.Errorf("%s state french notice = %q, want it localized with the state path", name, french)
		}
	}
}

func downNotice(t *testing.T, lang i18n.Language, layout host.RuntimeLayout, served servedInstance) string {
	t.Helper()
	text, err := daemonDownNotice(clitext.NewMessages(), lang, layout, served, daemonDownText)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func unnamedNotice(t *testing.T) string {
	t.Helper()
	text, err := clitext.NewMessages().Text(i18n.English, clitext.HealthDaemonUnnamed, nil)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestADaemonDownNoticeOnAStateWithoutAnIDStillSaysNoIDYet(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(statePath, []byte(`{"format": 1, "home": {"id": "h", "type": "category"}, "sessions": []}`), 0o600); err != nil {
		t.Fatal(err)
	}
	served := readServedInstance(statePath)
	if served.unreadable != nil || served.id != "" {
		t.Fatalf("state without an id read as %+v, want no id and no error", served)
	}
	if text := downNotice(t, i18n.English, testRuntime(t), served); text != unnamedNotice(t) {
		t.Fatalf("notice on a state without an id = %q, want the no-id-yet notice", text)
	}
}
