package main

import (
	"strings"
	"testing"
)

func isolateHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home+"/config")
	t.Setenv("XDG_STATE_HOME", home+"/state")
	t.Setenv("HERRSCHER_ENV_FILE", home+"/herrscher.env")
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
	for _, want := range []string{"gateway", "backend", "memory", "discord"} {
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
	if !strings.Contains(stdout, "modules\t") || !strings.Contains(stdout, "routage\t") {
		t.Fatalf("setup check printed %q, want the tab separated sections", stdout)
	}
}

func TestPluginListThroughTheRootPrintsTheModules(t *testing.T) {
	isolateHome(t)
	code, stdout, stderr := runCaptured(t, "plugin", "list")
	if code != 0 || stderr != "" {
		t.Fatalf("plugin list: code %d stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "github.com/Herrscherd/herrscher-claude-backend") {
		t.Fatalf("plugin list %q lacks the claude backend", stdout)
	}
}

func TestAccountListThroughTheRootReachesItsLeaf(t *testing.T) {
	isolateHome(t)
	if code, _, stderr := runCaptured(t, "account", "list"); code != 0 || stderr != "" {
		t.Fatalf("account list: code %d stderr %q", code, stderr)
	}
}
