package rtk

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func TestGovernedByRuleReadsTheProjectAndTheHome(t *testing.T) {
	quiet := writeSettings(t, t.TempDir(), `{}`)
	holding := writeSettings(t, t.TempDir(), `{"held":["ls"]}`)
	if !GovernedByRule("ls", quiet, holding) || !GovernedByRule("ls", holding, quiet) {
		t.Fatal("a rule of one of the two settings files was not seen")
	}
	if GovernedByRule("ls", quiet, t.TempDir()) {
		t.Fatal("no rule anywhere governed the command")
	}
}

func TestGovernedByRuleHoldsForASettingsFileItCannotRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(backendfixture.SettingsFile)), 0o755); err != nil {
		t.Fatal(err)
	}
	if !GovernedByRule("ls", dir, t.TempDir()) {
		t.Fatal("a settings file that cannot be read did not govern the command")
	}
	if !GovernedByRule("ls", writeSettings(t, t.TempDir(), `{not json`), t.TempDir()) {
		t.Fatal("a settings file that cannot be parsed did not govern the command")
	}
}
