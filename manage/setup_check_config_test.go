package manage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/terminalcmd"
)

func configFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSetupCheckReportsTheConfigValuesTheDaemonIgnores(t *testing.T) {
	section, troubled := configCheck(clitext.NewMessages(), configFile(t, `{"compactAt": 150, "approvals": {"pluginWrites": "alow"}}`))
	if !troubled || section.Tone != terminalcmd.SetupToneWarning {
		t.Fatalf("section = %+v, want a warning", section)
	}
	for _, want := range []string{`compactAt "150" read as unset`, `approvals.pluginWrites "alow" read as ask`} {
		if !strings.Contains(section.State, want) {
			t.Fatalf("state = %q, want %q", section.State, want)
		}
	}
	if (SetupReport{Sections: []SectionCheck{section}}).Broken() {
		t.Fatal("ignored values do not stop the daemon, the report must not be broken")
	}
}

func TestSetupCheckReportsAConfigFileTheDaemonCannotStartWithAsBroken(t *testing.T) {
	section, troubled := configCheck(clitext.NewMessages(), configFile(t, `{"compactAt": 70,`))
	if !troubled || section.Tone != terminalcmd.SetupToneBad || !(SetupReport{Sections: []SectionCheck{section}}).Broken() {
		t.Fatalf("section = %+v, want a broken report", section)
	}
}

func TestSetupCheckSaysNothingOfAConfigFileItReadsWhole(t *testing.T) {
	if section, troubled := configCheck(clitext.NewMessages(), configFile(t, `{"compactAt": 70}`)); troubled {
		t.Fatalf("section = %+v, want none", section)
	}
}
