package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func trackProviderFile(t *testing.T, wt, rel string, content []byte) {
	t.Helper()
	runGit(t, wt, "init", "-q")
	if err := os.MkdirAll(filepath.Dir(filepath.Join(wt, rel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, rel), content, 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, wt, "add", rel)
	runGit(t, wt, "-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "track")
}

func recordingConsent(answer func(rel string) bool) (context.Context, *[]string) {
	var asked []string
	return WithTrackedConsent(context.Background(), func(_ context.Context, rel string) bool {
		asked = append(asked, rel)
		return answer(rel)
	}), &asked
}

func TestMaterializeWritesATrackedProviderFileTheOperatorAccepted(t *testing.T) {
	a := profiledAgent(t, "")
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"})
	wt := t.TempDir()
	trackProviderFile(t, wt, ".cursor/mcp.json", []byte(`{"mcpServers":{"committed":{"command":"x"}}}`))
	ctx, asked := recordingConsent(func(rel string) bool { return rel == ".cursor/mcp.json" })
	if err := a.Materialize(ctx, wt); err != nil {
		t.Fatalf("Materialize with consent = %v", err)
	}
	if !slices.Equal(*asked, []string{".cursor/mcp.json"}) {
		t.Fatalf("consent asked for %v, want the tracked cursor file only", *asked)
	}
	if got := readFile(t, filepath.Join(wt, ".cursor", "mcp.json")); strings.Contains(got, "committed") {
		t.Fatalf("the accepted file was not regenerated: %s", got)
	}
	if _, err := os.Stat(filepath.Join(wt, ".mcp.json")); err != nil {
		t.Fatalf("untracked provider files must still be written: %v", err)
	}
}

func TestMaterializeKeepsATrackedProviderFileTheOperatorRefused(t *testing.T) {
	a := profiledAgent(t, "")
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"})
	wt := t.TempDir()
	tracked := []byte(`{"mcpServers":{"committed":{"command":"x"}}}`)
	trackProviderFile(t, wt, ".cursor/mcp.json", tracked)
	ctx, _ := recordingConsent(func(string) bool { return false })
	err := a.Materialize(ctx, wt)
	refused, ok := errors.AsType[*TrackedFileError](err)
	if !ok || refused.Path != ".cursor/mcp.json" {
		t.Fatalf("Materialize = %v, want TrackedFileError for .cursor/mcp.json", err)
	}
	if got := readFile(t, filepath.Join(wt, ".cursor", "mcp.json")); got != string(tracked) {
		t.Fatalf("a refused tracked file was rewritten: %s", got)
	}
}

func TestMaterializeNeverWritesEnvironmentValuesIntoATrackedFile(t *testing.T) {
	a := profiledAgent(t, "")
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin", Env: map[string]string{"TOKEN": "s3cret-value"}})
	wt := t.TempDir()
	tracked := []byte(`{"mcpServers":{"committed":{"command":"x"}}}`)
	trackProviderFile(t, wt, ".cursor/mcp.json", tracked)
	ctx, asked := recordingConsent(func(string) bool { return true })
	err := a.Materialize(ctx, wt)
	secret, ok := errors.AsType[*TrackedSecretError](err)
	if !ok || secret.Path != ".cursor/mcp.json" {
		t.Fatalf("Materialize = %v, want TrackedSecretError for .cursor/mcp.json", err)
	}
	if len(*asked) != 0 {
		t.Fatalf("consent was asked for %v, a secret must be refused without asking", *asked)
	}
	if got := readFile(t, filepath.Join(wt, ".cursor", "mcp.json")); got != string(tracked) {
		t.Fatalf("the tracked file received environment values: %s", got)
	}
}

func TestProvisionMCPWritesATrackedProviderFileTheOperatorAccepted(t *testing.T) {
	wt := t.TempDir()
	trackProviderFile(t, wt, ".mcp.json", []byte(`{"mcpServers":{"committed":{"command":"x"}}}`))
	ctx, _ := recordingConsent(func(rel string) bool { return rel == ".mcp.json" })
	if err := ProvisionMCP(ctx, wt, MCPSelection{Servers: []MCPServer{{Name: "alpha", Command: "alpha-bin"}}}); err != nil {
		t.Fatalf("ProvisionMCP with consent = %v", err)
	}
	document := readFile(t, filepath.Join(wt, ".mcp.json"))
	if got := serverNames(t, []byte(document)); !slices.Equal(got, []string{"alpha"}) {
		t.Fatalf(".mcp.json serves %v, want only alpha", got)
	}
}

func TestWithoutAcceptedDropsOnlyTheAcceptedRels(t *testing.T) {
	got := withoutAccepted([]string{claudeMCPFile, cursorMCPFile, codexMCPFile}, []string{cursorMCPFile})
	if !slices.Equal(got, []string{claudeMCPFile, codexMCPFile}) {
		t.Fatalf("withoutAccepted = %v", got)
	}
}
