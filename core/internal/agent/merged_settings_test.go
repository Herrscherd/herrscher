package agent

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/declaration"
)

const (
	sharingKind     = "sharingprobe"
	sharedSettings  = ".sharing/settings.json"
	replacedNotes   = ".sharing/NOTES.md"
	repoSettings    = `{"permissions":{"deny":["Bash(rm:*)"]},"hooks":{"PreToolUse":[{"hooks":[{"command":"mine"}]}]}}`
	agentSettings   = `{"permissions":{"allow":["Read"],"defaultMode":"acceptEdits"},"hooks":{"PreToolUse":[{"hooks":[{"command":"ours"}]}]}}`
	trackedDocument = `{"committed":true}`
)

func sharingAgent(t *testing.T, settings string) Agent {
	t.Helper()
	if _, declared := declaration.Of(sharingKind); !declared {
		backendfixture.DeclareSharing(&contracts.Default, sharingKind, sharedSettings, replacedNotes)
	}
	profile := profiledAgent(t, "")
	profile.Backend = sharingKind
	profile.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"})
	writeAgentFile(t, profile, settingsFile, settings)
	return profile
}

func materializeSharing(t *testing.T, profile Agent, wt string) {
	t.Helper()
	if err := (Workspaces{}).Materialize(t.Context(), profile, wt, testHerrscherBin); err != nil {
		t.Fatalf("Materialize = %v", err)
	}
}

func requireSettings(t *testing.T, wt string, present, absent []string) {
	t.Helper()
	got := readFile(t, filepath.Join(wt, sharedSettings))
	for _, want := range present {
		if !strings.Contains(got, want) {
			t.Fatalf("%s lacks %s:\n%s", sharedSettings, want, got)
		}
	}
	for _, unwanted := range absent {
		if strings.Contains(got, unwanted) {
			t.Fatalf("%s holds %s:\n%s", sharedSettings, unwanted, got)
		}
	}
}

func writeShared(t *testing.T, wt, content string) {
	t.Helper()
	path := filepath.Join(wt, sharedSettings)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMaterializeMergesIntoTheSettingsTheRepositoryTracksWithoutAsking(t *testing.T) {
	wt := t.TempDir()
	trackProviderFile(t, wt, sharedSettings, []byte(repoSettings))
	ctx, asked := recordingConsent(func(string) bool { return false })
	if err := (Workspaces{}).Materialize(ctx, sharingAgent(t, agentSettings), wt, testHerrscherBin); err != nil {
		t.Fatalf("Materialize = %v", err)
	}
	if len(*asked) != 0 {
		t.Fatalf("consent asked for %v, want no question for a merged file", *asked)
	}
	requireSettings(t, wt, []string{`"Bash(rm:*)"`, `"mine"`, `"ours"`, `"Read"`, `"acceptEdits"`, backendfixture.ApprovedServersKey}, nil)
}

func TestMaterializeTakesBackOnlyWhatItAddedBefore(t *testing.T) {
	wt := t.TempDir()
	writeShared(t, wt, repoSettings)
	profile := sharingAgent(t, agentSettings)
	materializeSharing(t, profile, wt)
	writeAgentFile(t, profile, settingsFile, `{"permissions":{"allow":["Grep"]}}`)
	materializeSharing(t, profile, wt)
	requireSettings(t, wt, []string{`"Bash(rm:*)"`, `"mine"`, `"Grep"`}, []string{`"ours"`, `"Read"`, "acceptEdits"})
}

func TestMaterializeKeepsAPermissionAddedByHandSinceTheLastGeneration(t *testing.T) {
	wt := t.TempDir()
	profile := sharingAgent(t, agentSettings)
	materializeSharing(t, profile, wt)
	edited := strings.Replace(readFile(t, filepath.Join(wt, sharedSettings)), `"Read"`, `"Read", "Bash(make:*)"`, 1)
	writeShared(t, wt, edited)
	materializeSharing(t, profile, wt)
	requireSettings(t, wt, []string{`"Bash(make:*)"`, `"Read"`}, nil)
}

func TestMaterializeRefusesASettingTheRepositorySetsDifferently(t *testing.T) {
	wt := t.TempDir()
	const held = `{"permissions":{"defaultMode":"plan"}}`
	writeShared(t, wt, held)
	err := (Workspaces{}).Materialize(t.Context(), sharingAgent(t, agentSettings), wt, testHerrscherBin)
	conflict, ok := errors.AsType[*SettingsKeyError](err)
	if !ok || conflict.Key != "permissions.defaultMode" || conflict.Path != sharedSettings {
		t.Fatalf("Materialize = %v, want the conflicting key named", err)
	}
	if got := readFile(t, filepath.Join(wt, sharedSettings)); got != held {
		t.Fatalf("the refused settings changed: %s", got)
	}
}

func TestMaterializeRefusesSettingsThatAreNotAnObject(t *testing.T) {
	for _, held := range []string{`[]`, `null`, `{"hooks":`} {
		wt := t.TempDir()
		writeShared(t, wt, held)
		err := (Workspaces{}).Materialize(t.Context(), sharingAgent(t, agentSettings), wt, testHerrscherBin)
		if _, ok := errors.AsType[*SettingsFormatError](err); !ok {
			t.Fatalf("settings %s: Materialize = %v, want SettingsFormatError", held, err)
		}
	}
}

func TestMaterializeAdoptsTheFootprintOfAnOlderHerrscher(t *testing.T) {
	wt := t.TempDir()
	writeShared(t, wt, `{"enabledMcpjsonServers":["old"],"permissions":{"allow":["Stale","Kept"],"deny":["Bash(rm:*)"]},"hooks":{"PreToolUse":[{"hooks":[{"command":"stale-hook"}]}]}}`)
	const legacy = `{"validated":{},"pending":{},"settings":{"created":false,"servers":["old"],"allow":["Stale"],"groups":[{"event":"PreToolUse","group":{"hooks":[{"command":"stale-hook"}]}}]}}`
	if err := os.MkdirAll(filepath.Join(wt, herrscherDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, footprintFile), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	profile := sharingAgent(t, agentSettings)
	err := withHome(wt, func(home homeFS) error {
		merged := []contracts.MergedFile{{Path: sharedSettings, Lists: []string{"permissions.allow", "hooks"}}}
		recorded, readErr := readMergeFootprints(home, merged)
		if readErr != nil {
			return readErr
		}
		plans, planErr := planMerges(home, recorded, merged, nil)
		if planErr != nil {
			return planErr
		}
		return applyMerges(home, plans)
	})
	if err != nil {
		t.Fatal(err)
	}
	requireSettings(t, wt, []string{`"Kept"`, `"Bash(rm:*)"`}, []string{"enabledMcpjsonServers", `"Stale"`, "stale-hook"})
	materializeSharing(t, profile, wt)
}

func TestMaterializeReplacesTrackedNotesEvenWhenAServerCarriesASecret(t *testing.T) {
	wt := t.TempDir()
	trackProviderFile(t, wt, replacedNotes, []byte("repository notes"))
	profile := sharingAgent(t, `{}`)
	profile.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin", Env: map[string]string{"TOKEN": "s3cret-value"}})
	materializeSharing(t, profile, wt)
	if got := readFile(t, filepath.Join(wt, replacedNotes)); got != "PERSONA" {
		t.Fatalf("notes = %q, want the persona", got)
	}
	if raw := readFile(t, filepath.Join(wt, replacedNotes)); strings.Contains(raw, "s3cret-value") {
		t.Fatal("the notes carry the secret")
	}
}

func TestARefusedFileLeavesTheRestOfTheWorkspaceWithoutItsServers(t *testing.T) {
	wt := t.TempDir()
	trackProviderFile(t, wt, fixtureFile, []byte(trackedDocument))
	ctx, _ := recordingConsent(func(string) bool { return false })
	err := (Workspaces{}).Materialize(ctx, sharingAgent(t, agentSettings), wt, testHerrscherBin)
	if !IsFileRefusal(err) {
		t.Fatalf("Materialize = %v, want the refusal of the tracked file", err)
	}
	if got := readFile(t, filepath.Join(wt, fixtureFile)); got != trackedDocument {
		t.Fatalf("the refused file was rewritten: %s", got)
	}
	requireSettings(t, wt, []string{`"ours"`}, []string{backendfixture.ApprovedServersKey})
	if got := readFile(t, filepath.Join(wt, replacedNotes)); got != "PERSONA" {
		t.Fatalf("notes = %q, want the persona", got)
	}
}

func TestSelfToolsAloneLeaveATrackedFileWithoutAsking(t *testing.T) {
	ensureFixtureDeclared()
	wt := t.TempDir()
	trackProviderFile(t, wt, fixtureFile, []byte(trackedDocument))
	ctx, asked := recordingConsent(func(string) bool { return true })
	if err := (Workspaces{}).ProvisionMCP(ctx, SessionWorkspace{Worktree: wt, Kind: backendfixture.Kind}); err != nil {
		t.Fatalf("ProvisionMCP = %v", err)
	}
	if len(*asked) != 0 {
		t.Fatalf("consent asked for %v, want no question for the self tools alone", *asked)
	}
	if got := readFile(t, filepath.Join(wt, fixtureFile)); got != trackedDocument {
		t.Fatalf("the tracked file was rewritten: %s", got)
	}
}

func TestGitIgnoresTheDirectoriesABackendDeclaresWhole(t *testing.T) {
	sharingAgent(t, `{}`)
	excludes := materializedGitExcludes()
	if !slices.Contains(excludes, "/.sharing/") || !slices.Contains(excludes, "/"+fixtureFile) {
		t.Fatalf("git excludes = %v, want the whole directory and the file beside it", excludes)
	}
}

func TestAWorkspaceWithoutAgentHooksOnlyTheApprovalsItAsksFor(t *testing.T) {
	ensureFixtureDeclared()
	for _, asked := range []bool{false, true} {
		wt := t.TempDir()
		if err := (Workspaces{}).ProvisionMCP(t.Context(), SessionWorkspace{Worktree: wt, Kind: backendfixture.Kind, Approvals: asked}); err != nil {
			t.Fatal(err)
		}
		hooks := readFixtureWorkspace(t, wt).Hooks
		if hooked := len(hooks) == 1; hooked != asked {
			t.Fatalf("approvals asked = %v, hooks = %+v", asked, hooks)
		}
		if asked && hooks[0].Timeout != HookWait {
			t.Fatalf("hook timeout = %s, want %s", hooks[0].Timeout, HookWait)
		}
	}
}

func TestAWorkspaceRequiresItsServersOnlyOnTheBackendOfItsAgent(t *testing.T) {
	const reach = "commandonlyprobe"
	backendfixture.DeclareCommandOnly(&contracts.Default, reach)
	remote := MCPServer{Name: "remote", URL: "https://mcp.example.test/mcp"}
	profile := profiledAgent(t, "")
	profile.MCPSource = sourceOf(remote)
	profile.Launched = reach
	if err := (Workspaces{}).Materialize(t.Context(), profile, t.TempDir(), testHerrscherBin); err != nil {
		t.Fatalf("agent of another backend: Materialize = %v", err)
	}
	if err := (Workspaces{}).ProvisionMCP(t.Context(), SessionWorkspace{Worktree: t.TempDir(), Kind: reach, Selection: MCPSelection{Servers: []MCPServer{remote}}}); err != nil {
		t.Fatalf("no agent: ProvisionMCP = %v", err)
	}
	profile.Backend = reach
	err := (Workspaces{}).Materialize(t.Context(), profile, t.TempDir(), testHerrscherBin)
	if refused, ok := errors.AsType[*contracts.UnsupportedServerError](err); !ok || refused.Server != "remote" {
		t.Fatalf("agent of that backend: Materialize = %v, want the unsupported server", err)
	}
}
