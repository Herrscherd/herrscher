package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func gatewayPlugin(body string) []plugin.Plugin {
	return []plugin.Plugin{{
		Manifest: contracts.Manifest{Kind: "fake"},
		Skills:   treeOf(map[string]string{"demo": body}),
	}}
}

func TestAPluginSkillFollowsItsShippedTextWhenTheCopyIsUnmodified(t *testing.T) {
	dst := t.TempDir()
	installPluginSkills(context.Background(), testMessages(), testLang(), gatewayPlugin("v0.40"), noEnv, dst)

	out, _ := installPluginSkills(context.Background(), testMessages(), testLang(), gatewayPlugin("v0.41"), noEnv, dst)
	if !slices.Contains(out.Updated, "demo") {
		t.Fatalf("outcome = %+v, want demo refreshed to the shipped text", out)
	}
	body, err := os.ReadFile(filepath.Join(dst, "demo", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "v0.41" {
		t.Fatalf("skill = %q, want the newly shipped text", body)
	}
}

func TestAPluginSkillEditedByTheUserIsKeptWhenTheShippedTextChanges(t *testing.T) {
	dst := t.TempDir()
	installPluginSkills(context.Background(), testMessages(), testLang(), gatewayPlugin("v0.40"), noEnv, dst)
	mine := filepath.Join(dst, "demo", "SKILL.md")
	if err := os.WriteFile(mine, []byte("my own notes"), 0o600); err != nil {
		t.Fatal(err)
	}

	out, _ := installPluginSkills(context.Background(), testMessages(), testLang(), gatewayPlugin("v0.41"), noEnv, dst)
	if !slices.Contains(out.Diverged, "demo") || slices.Contains(out.Updated, "demo") {
		t.Fatalf("outcome = %+v, want demo reported as diverged, not overwritten", out)
	}
	body, err := os.ReadFile(mine)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "my own notes" {
		t.Fatalf("user copy = %q, want it kept", body)
	}
}
