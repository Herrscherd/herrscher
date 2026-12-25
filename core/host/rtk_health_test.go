package host

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func TestMeasuredRTKReadsTheOperatorSettingsNotTheDaemonDirectory(t *testing.T) {
	home, dir := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	writeShellSettings(t, dir, `{"hooks":["rtk hook run"]}`)
	t.Chdir(dir)
	if measuredRTK().UserHook {
		t.Fatal("health read the project settings of the daemon directory")
	}
	writeShellSettings(t, home, `{"hooks":["rtk hook run"]}`)
	if !measuredRTK().UserHook {
		t.Fatal("health missed the operator's own rtk hook")
	}
}

func writeShellSettings(t *testing.T, dir, body string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(backendfixture.SettingsFile))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
