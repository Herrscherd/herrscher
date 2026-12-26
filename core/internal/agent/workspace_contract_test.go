package agent

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func workspaceAgent(t *testing.T, soul string) Agent {
	t.Helper()
	a, err := NewStore(t.TempDir()).Create(CreateSpec{Name: "roblox", Soul: soul})
	if err != nil {
		t.Fatal(err)
	}
	a.MCPSource = sourceOf()
	return fixtureAgent(a)
}

func writeSharedUserFile(t *testing.T, a Agent, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(filepath.Dir(a.Home), userFile), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func serverNamed(t *testing.T, document backendfixture.Workspace, name string) backendfixture.WorkspaceServer {
	t.Helper()
	for idx := range document.Servers {
		if document.Servers[idx].Name == name {
			return document.Servers[idx]
		}
	}
	t.Fatalf("no server %q in the workspace: %+v", name, document.Servers)
	return backendfixture.WorkspaceServer{}
}

func TestWorkspacePersonaHasTheWorktreeSubstituted(t *testing.T) {
	a := workspaceAgent(t, "I work in {{WORKTREE}}")
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	persona := readFixtureWorkspace(t, wt).Persona
	if persona != "I work in "+wt {
		t.Fatalf("persona = %q, want the worktree substituted for the token", persona)
	}
}

func TestWorkspaceUserIsTheSharedUserNotesWithTheWorktreeSubstituted(t *testing.T) {
	a := workspaceAgent(t, "PERSONA")
	writeSharedUserFile(t, a, "user works at {{WORKTREE}}")
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	user := readFixtureWorkspace(t, wt).User
	if user == nil {
		t.Fatal("user = nil, want the user notes with the worktree substituted")
	}
	if *user != "user works at "+wt {
		t.Fatalf("user = %q, want the user notes with the worktree substituted", *user)
	}
}

func TestWorkspaceUserIsNilWithoutAUserFile(t *testing.T) {
	a := workspaceAgent(t, "PERSONA")
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	if user := readFixtureWorkspace(t, wt).User; user != nil {
		t.Fatalf("user = %q, want nil without a USER.md", *user)
	}
}

func TestWorkspaceServesTheHerrscherServerWithTheBinaryAndMCPArguments(t *testing.T) {
	a := workspaceAgent(t, "PERSONA")
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	self := serverNamed(t, readFixtureWorkspace(t, wt), SelfToolsServer)
	if self.Command != testHerrscherBin || !slices.Equal(self.Args, []string{"mcp"}) {
		t.Fatalf("herrscher server = command %q args %v, want %q [mcp]", self.Command, self.Args, testHerrscherBin)
	}
}

func TestWorkspaceOmitsTheHerrscherServerWithoutABinary(t *testing.T) {
	a := workspaceAgent(t, "PERSONA")
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, ""); err != nil {
		t.Fatal(err)
	}
	for _, server := range readFixtureWorkspace(t, wt).Servers {
		if server.Name == SelfToolsServer {
			t.Fatalf("the workspace serves %q without a binary to run: %+v", SelfToolsServer, server)
		}
	}
}

func TestWorkspaceOAuthServerBecomesARelayWithoutTheToken(t *testing.T) {
	a := workspaceAgent(t, "PERSONA")
	a.MCPSource = sourceOf(oauthRelayServers()...)
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(wt, fixtureFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), relayTestSecret) {
		t.Fatalf("the workspace carries the OAuth token:\n%s", raw)
	}
	linear := serverNamed(t, readFixtureWorkspace(t, wt), "linear")
	wantArgs := []string{"mcp", "relay", "linear", "https://mcp.example.test/mcp"}
	if linear.Command != testHerrscherBin || !slices.Equal(linear.Args, wantArgs) {
		t.Fatalf("relay = command %q args %v, want %q %v", linear.Command, linear.Args, testHerrscherBin, wantArgs)
	}
	if !slices.Equal(linear.EnvForward, []string{"HERRSCHER_SESSION", "HERRSCHER_SESSION_TOKEN"}) {
		t.Fatalf("relay envForward = %v, want the session variables by name", linear.EnvForward)
	}
	if len(linear.Env) != 0 || len(linear.Headers) != 0 {
		t.Fatalf("relay carries env %v or headers %v, want neither", linear.Env, linear.Headers)
	}
}

func TestWorkspaceApprovalHookFailsClosedOnTheHerrscherBinary(t *testing.T) {
	a := workspaceAgent(t, "PERSONA")
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	hooks := readFixtureWorkspace(t, wt).Hooks
	if len(hooks) != 1 {
		t.Fatalf("hooks = %+v, want exactly the approval hook", hooks)
	}
	hook := hooks[0]
	if hook.Event != "PreToolUse" || !hook.FailClosed || !slices.Equal(hook.Command, []string{testHerrscherBin, "approve", "hook"}) {
		t.Fatalf("approval hook = %+v, want PreToolUse fail-closed running the approve hook verb", hook)
	}
}

func TestWorkspaceApprovalHookCarriesTheRTKFlagWhenOn(t *testing.T) {
	a := workspaceAgent(t, "PERSONA")
	a.RTK = true
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	hook := readFixtureWorkspace(t, wt).Hooks[0]
	if !slices.Equal(hook.Command, []string{testHerrscherBin, "approve", "hook", "--rtk"}) {
		t.Fatalf("approval hook command = %v, want the rtk flag", hook.Command)
	}
}

func TestWorkspaceHasNoApprovalHookWithoutABinary(t *testing.T) {
	a := workspaceAgent(t, "PERSONA")
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, ""); err != nil {
		t.Fatal(err)
	}
	if hooks := readFixtureWorkspace(t, wt).Hooks; len(hooks) != 0 {
		t.Fatalf("hooks = %+v without a binary to run", hooks)
	}
}

func TestMaterializeRefusedByTheBackendWritesNothing(t *testing.T) {
	a := workspaceAgent(t, backendfixture.FailPersona)
	wt := t.TempDir()
	err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin)
	if !errors.Is(err, backendfixture.ErrWorkspaceRefused) {
		t.Fatalf("MaterializeAs = %v, want the backend refusal", err)
	}
	entries, readErr := os.ReadDir(wt)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("a refused workspace wrote %d entries into the worktree", len(entries))
	}
}

func TestMaterializeOfAnUndeclaredBackendIsATypedError(t *testing.T) {
	a := workspaceAgent(t, "PERSONA")
	a.Backend = "undeclared-backend"
	err := (Workspaces{}).Materialize(t.Context(), a, t.TempDir(), testHerrscherBin)
	if _, ok := errors.AsType[*UnknownBackendError](err); !ok {
		t.Fatalf("MaterializeAs = %v, want UnknownBackendError", err)
	}
}
