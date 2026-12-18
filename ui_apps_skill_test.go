package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestTheUIAppsSkillIsShippedWithItsCommands(t *testing.T) {
	dst := t.TempDir()
	out, notes := installPluginSkills(context.Background(), testMessages(), testLang(), []contracts.Plugin{herrscherSkillsPlugin()}, noEnv, dst)
	if len(notes) != 0 {
		t.Fatalf("the shipped skill has nothing to explain, got %v", notes)
	}
	if !slices.Contains(out.Installed, "ui-apps") {
		t.Fatalf("installed = %v, want the ui-apps skill among them", out.Installed)
	}
	body, err := os.ReadFile(filepath.Join(dst, "ui-apps", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "herrscher ui apps set --id") {
		t.Fatalf("the skill does not teach the set command")
	}
}
