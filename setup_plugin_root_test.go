package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/config"
)

func isolateHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home+"/config")
	t.Setenv("XDG_STATE_HOME", home+"/state")
	t.Setenv("HERRSCHER_ENV_FILE", home+"/herrscher.env")
	t.Setenv("HERRSCHER_STATE_DIR", home+"/herrscher")
}

func TestBareSetupShowsTheFamilyHelpThroughTheRoot(t *testing.T) {
	isolateHome(t)
	code, stdout, stderr := runCaptured(t, "setup")
	if code != 0 || stderr != "" {
		t.Fatalf("setup: code %d stderr %q, want silent success", code, stderr)
	}
	if !strings.HasPrefix(stdout, "setup <check|screen|run>\n") {
		t.Fatalf("setup printed %q, want the family synopsis", stdout)
	}
	for _, leaf := range []string{"  check ", "  screen ", "  run "} {
		if !strings.Contains(stdout, leaf) {
			t.Fatalf("family help %q lacks the leaf %q", stdout, leaf)
		}
	}
}

func TestSetupRunListThroughTheRootPrintsTheCatalog(t *testing.T) {
	isolateHome(t)
	code, stdout, stderr := runCaptured(t, "setup", "run", "--list")
	if code != 0 || stderr != "" {
		t.Fatalf("setup run --list: code %d stderr %q", code, stderr)
	}
	for _, want := range []string{"gateway", "backend", "memory"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("catalog %q lacks %q", stdout, want)
		}
	}
}

func TestSetupCheckThroughTheRootPrintsTheReport(t *testing.T) {
	isolateHome(t)
	code, stdout, _ := runCaptured(t, "setup", "check")
	if code != 0 && code != 1 {
		t.Fatalf("setup check exited %d, want the report with 0 or 1", code)
	}
	if !strings.Contains(stdout, "modules\t") || strings.Count(stdout, "\t") < 2 {
		t.Fatalf("setup check printed %q, want the tab separated sections", stdout)
	}
}

func TestTheTerminalFamiliesRunWithAnUnreadableConfiguration(t *testing.T) {
	isolateHome(t)
	path := config.DefaultPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runCaptured(t, "models", "list"); code == 0 {
		t.Fatalf("models list accepted the broken configuration, so this test proves nothing: %q", stderr)
	}
	for _, args := range [][]string{{"setup", "run", "--list"}, {"plugin", "list"}, {"account", "list"}} {
		if code, _, stderr := runCaptured(t, args...); code != 0 {
			t.Fatalf("%v with a broken configuration: code %d stderr %q, want it to run", args, code, stderr)
		}
	}
}

func TestPluginListThroughTheRootPrintsTheModules(t *testing.T) {
	isolateHome(t)
	code, stdout, stderr := runCaptured(t, "plugin", "list")
	if code != 0 || stderr != "" {
		t.Fatalf("plugin list: code %d stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "github.com/Herrscherd/") {
		t.Fatalf("plugin list %q lacks a module path", stdout)
	}
}

func TestAccountListThroughTheRootReachesItsLeaf(t *testing.T) {
	isolateHome(t)
	if code, _, stderr := runCaptured(t, "account", "list"); code != 0 || stderr != "" {
		t.Fatalf("account list: code %d stderr %q", code, stderr)
	}
}
