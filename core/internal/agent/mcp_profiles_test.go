package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/gitenv"
)

func profilesServers() []MCPServer {
	return []MCPServer{
		{Name: "alpha", Type: TransportStdio, Command: "alpha-bin", Args: []string{"serve"}},
		{Name: "beta", Type: TransportStdio, Command: "beta-bin", Env: map[string]string{"BETA_TOKEN": "secret-beta"}},
		{Name: "gamma", Type: TransportStdio, Command: "gamma-bin"},
	}
}

func sourceOf(servers ...MCPServer) MCPSource {
	return func() ([]MCPServer, error) {
		return slices.Clone(servers), nil
	}
}

func profiledAgent(t *testing.T, profiles string) Agent {
	t.Helper()
	a, err := NewStore(t.TempDir()).Create(CreateSpec{Name: "roblox", Soul: "PERSONA"})
	if err != nil {
		t.Fatal(err)
	}
	a.MCPSource = sourceOf(profilesServers()...)
	if profiles != "" {
		writeAgentFile(t, a, mcpProfilesFile, profiles)
	}
	return fixtureAgent(a)
}

func writeAgentFile(t *testing.T, a Agent, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(a.Home, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func documentOf(t *testing.T, a Agent, role string) []byte {
	t.Helper()
	a.Role = role
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, ""); err != nil {
		t.Fatal(err)
	}
	return readFileBytes(t, filepath.Join(wt, fixtureFile))
}

func serverNames(t *testing.T, document []byte) []string {
	t.Helper()
	var workspace backendfixture.Workspace
	if err := json.Unmarshal(document, &workspace); err != nil {
		t.Fatalf("selected workspace does not parse: %v\n%s", err, document)
	}
	names := make([]string, 0, len(workspace.Servers))
	for idx := range workspace.Servers {
		names = append(names, workspace.Servers[idx].Name)
	}
	return names
}

func TestSelectMCPKeepsOnlyTheRoleServers(t *testing.T) {
	a := profiledAgent(t, `{"worker": ["alpha", "beta"]}`)
	selection, err := a.SelectMCP(RoleWorker)
	if err != nil {
		t.Fatal(err)
	}
	if !selection.Applied || selection.Role != RoleWorker {
		t.Fatalf("profile not applied: %+v", selection)
	}
	if !slices.Equal(selection.Kept, []string{"alpha", "beta"}) || !slices.Equal(selection.Dropped, []string{"gamma"}) {
		t.Fatalf("kept %v, dropped %v", selection.Kept, selection.Dropped)
	}
	if got := serverNames(t, documentOf(t, a, selection.Role)); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("document holds %v, want alpha and beta", got)
	}
}

func TestSelectMCPPreservesRawServerEntries(t *testing.T) {
	a := profiledAgent(t, `{"worker": ["beta"]}`)
	selection, err := a.SelectMCP(RoleWorker)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(documentOf(t, a, selection.Role)), `"BETA_TOKEN": "secret-beta"`) {
		t.Fatalf("env of the kept server lost:\n%s", documentOf(t, a, selection.Role))
	}
	if !json.Valid(documentOf(t, a, selection.Role)) {
		t.Fatalf("selected document is not valid JSON:\n%s", documentOf(t, a, selection.Role))
	}
}

func TestSelectMCPWithoutProfileKeepsEveryServer(t *testing.T) {
	a := profiledAgent(t, "")
	want := documentOf(t, a, "")
	selection, err := a.SelectMCP(RoleWorker)
	if err != nil {
		t.Fatal(err)
	}
	if selection.Applied || selection.Kept == nil || selection.Dropped != nil {
		t.Fatalf("no profile must not drop anything: %+v", selection)
	}
	if !bytes.Equal(documentOf(t, a, selection.Role), want) {
		t.Fatalf("document changed without a profile:\n%s", documentOf(t, a, selection.Role))
	}
}

func TestSelectMCPRoleWithoutEntryKeepsEveryServer(t *testing.T) {
	a := profiledAgent(t, `{}`)
	want := documentOf(t, a, "")
	for _, role := range []string{"", RoleWorker} {
		selection, err := a.SelectMCP(role)
		if err != nil {
			t.Fatalf("role %q: %v", role, err)
		}
		if selection.Applied || !bytes.Equal(documentOf(t, a, selection.Role), want) {
			t.Fatalf("role %q changed the document: %+v", role, selection)
		}
	}
}

func TestSelectMCPLeavesDisabledServersOutOfEveryRole(t *testing.T) {
	a := profiledAgent(t, `{"worker": ["alpha", "beta"]}`)
	servers := profilesServers()
	servers[1].Disabled = true
	a.MCPSource = sourceOf(servers...)
	for _, role := range []string{"", RoleWorker} {
		selection, err := a.SelectMCP(role)
		if err != nil {
			t.Fatalf("role %q: %v", role, err)
		}
		if slices.Contains(selection.Kept, "beta") || slices.Contains(selection.Dropped, "beta") {
			t.Fatalf("role %q: disabled beta listed as kept %v or dropped %v", role, selection.Kept, selection.Dropped)
		}
		if got := serverNames(t, documentOf(t, a, selection.Role)); slices.Contains(got, "beta") {
			t.Fatalf("role %q: disabled beta written into %v", role, got)
		}
	}
}

func TestSelectMCPWithoutRegistrySourceIsATypedError(t *testing.T) {
	a := profiledAgent(t, "")
	a.MCPSource = nil
	if _, err := a.SelectMCP(""); !errors.Is(err, ErrMCPSourceMissing) {
		t.Fatalf("an agent without a registry source = %v, want ErrMCPSourceMissing", err)
	}
}

func TestSelectMCPSourceErrorIsReturned(t *testing.T) {
	a := profiledAgent(t, "")
	a.MCPSource = func() ([]MCPServer, error) { return nil, errors.New("vault locked") }
	if _, err := a.SelectMCP(""); err == nil || !strings.Contains(err.Error(), "vault locked") {
		t.Fatalf("SelectMCP = %v, want the registry error", err)
	}
}

func TestSelectMCPRejectsRolesTheProvisioningDoesNotAssign(t *testing.T) {
	for _, role := range []string{"lead", "Worker", "workers", "reviewer"} {
		t.Run("argument "+role, func(t *testing.T) {
			a := profiledAgent(t, `{"worker": ["alpha"]}`)
			_, err := a.SelectMCP(role)
			roleErr, ok := errors.AsType[*UnassignableRoleError](err)
			if !ok || roleErr.Role != role || roleErr.InProfile {
				t.Fatalf("SelectMCP(%q) = %v, want UnassignableRoleError for the role", role, err)
			}
		})
	}
}

func TestSelectMCPRejectsProfileKeysThatAreNotAssignableRoles(t *testing.T) {
	for _, key := range []string{"lead", "Worker", "workers", "typo"} {
		t.Run(key, func(t *testing.T) {
			a := profiledAgent(t, `{"worker": ["alpha"], "`+key+`": ["beta"]}`)
			_, err := a.SelectMCP(RoleWorker)
			roleErr, ok := errors.AsType[*UnassignableRoleError](err)
			if !ok || roleErr.Role != key || !roleErr.InProfile {
				t.Fatalf("SelectMCP = %v, want UnassignableRoleError naming %q from the profile", err, key)
			}
			if !strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), RoleWorker) {
				t.Fatalf("error does not name the key and the accepted roles: %v", err)
			}
		})
	}
}

func TestSelectMCPBadProfileKeyFailsSessionsWithoutRoleToo(t *testing.T) {
	a := profiledAgent(t, `{"lead": ["alpha"]}`)
	if _, err := a.SelectMCP(""); err == nil {
		t.Fatal("a profile with a key that is not assignable must fail every session")
	}
}

func TestSelectMCPNullProfileEntryIsAnError(t *testing.T) {
	a := profiledAgent(t, `{"worker": null}`)
	_, err := a.SelectMCP(RoleWorker)
	nullErr, ok := errors.AsType[*NullProfileEntryError](err)
	if !ok || nullErr.Role != RoleWorker {
		t.Fatalf("SelectMCP = %v, want NullProfileEntryError for worker", err)
	}
}

func TestDelegationRole(t *testing.T) {
	cases := []struct {
		name   string
		parent string
		want   string
	}{
		{name: "top level session has no role", parent: "", want: ""},
		{name: "session spawned by a lead is a worker", parent: "lead-session", want: RoleWorker},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DelegationRole(tc.parent); got != tc.want {
				t.Fatalf("DelegationRole(%q) = %q, want %q", tc.parent, got, tc.want)
			}
		})
	}
}

func TestSelectMCPUnknownServerIsAnError(t *testing.T) {
	a := profiledAgent(t, `{"worker": ["alpha", "ghost"]}`)
	_, err := a.SelectMCP(RoleWorker)
	profileErr, ok := errors.AsType[*UnknownProfileServerError](err)
	if !ok {
		t.Fatalf("want UnknownProfileServerError, got %v", err)
	}
	if profileErr.Role != RoleWorker || profileErr.Server != "ghost" {
		t.Fatalf("error names role %q server %q", profileErr.Role, profileErr.Server)
	}
	if !strings.Contains(err.Error(), mcpProfilesFile) || !strings.Contains(err.Error(), "ghost") {
		t.Fatalf("error text does not name the file and server: %v", err)
	}
}

func TestSelectMCPMalformedProfileIsAnError(t *testing.T) {
	a := profiledAgent(t, `{"worker": `)
	if _, err := a.SelectMCP(RoleWorker); err == nil {
		t.Fatal("malformed mcp-profiles.json must fail")
	}
}

func TestMaterializeAppliesTheRoleProfileToTheWorkspace(t *testing.T) {
	a := profiledAgent(t, `{"worker": ["alpha", "beta"]}`)
	a.Role = RoleWorker
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, ""); err != nil {
		t.Fatal(err)
	}
	names := serverNames(t, readFileBytes(t, filepath.Join(wt, fixtureFile)))
	if !slices.Equal(names, []string{"alpha", "beta"}) {
		t.Fatalf("workspace holds %v, want the role's servers only", names)
	}
}

func TestMaterializeWithoutRoleKeepsEveryServerInTheWorkspace(t *testing.T) {
	a := profiledAgent(t, `{"worker": ["alpha"]}`)
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, ""); err != nil {
		t.Fatal(err)
	}
	names := serverNames(t, readFileBytes(t, filepath.Join(wt, fixtureFile)))
	if !slices.Equal(names, []string{"alpha", "beta", "gamma"}) {
		t.Fatalf("workspace holds %v without a role, want every server", names)
	}
}

func TestMaterializeUnknownProfileServerWritesNothing(t *testing.T) {
	a := profiledAgent(t, `{"worker": ["ghost"]}`)
	a.Role = RoleWorker
	wt := t.TempDir()
	runGit(t, wt, "init", "-q")
	excludeBefore := readFileOrEmpty(t, filepath.Join(wt, ".git", "info", "exclude"))
	err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin)
	if _, ok := errors.AsType[*UnknownProfileServerError](err); !ok {
		t.Fatalf("want UnknownProfileServerError, got %v", err)
	}
	for _, name := range []string{fixtureFile} {
		if _, statErr := os.Stat(filepath.Join(wt, name)); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("%s written despite the error: %v", name, statErr)
		}
	}
	if readFileOrEmpty(t, filepath.Join(wt, ".git", "info", "exclude")) != excludeBefore {
		t.Fatal("git excludes written despite the error")
	}
}

func TestMaterializeNullProfileEntryWritesNothing(t *testing.T) {
	a := profiledAgent(t, `{"worker": null}`)
	a.Role = RoleWorker
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err == nil {
		t.Fatal("a null profile entry must fail the materialization")
	}
	if _, statErr := os.Stat(filepath.Join(wt, ".mcp.json")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf(".mcp.json written despite the error: %v", statErr)
	}
}

func TestMaterializeWritesServerFilesOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not enforced on Windows")
	}
	a := profiledAgent(t, `{"worker": ["alpha"]}`)
	a.Role = RoleWorker
	wt := t.TempDir()
	serverFiles := []string{filepath.Join(wt, fixtureFile)}
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	for _, path := range serverFiles {
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	for _, path := range serverFiles {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Fatalf("%s mode = %o, want 600", filepath.Base(path), mode)
		}
	}
}

func TestMaterializeRefusesSymlinkedFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symbolic links needs privileges on Windows")
	}
	materialize := func(ctx context.Context, a Agent, wt string) error {
		return (Workspaces{}).Materialize(ctx, a, wt, testHerrscherBin)
	}
	cases := []struct {
		rel string
		run func(context.Context, Agent, string) error
	}{
		{fixtureFile, materialize},
	}
	for _, tc := range cases {
		t.Run(tc.rel, func(t *testing.T) {
			target, err := materializeOverSymlink(t, tc.rel, tc.run)
			if _, ok := errors.AsType[*SymlinkedFileError](err); !ok {
				t.Fatalf("error = %v, want the symbolic link refused", err)
			}
			requireUntouchedTarget(t, target)
		})
	}
}

func materializeOverSymlink(t *testing.T, rel string, run func(context.Context, Agent, string) error) (string, error) {
	t.Helper()
	a := profiledAgent(t, `{"worker": ["alpha"]}`)
	a.Role = RoleWorker
	writeAgentFile(t, a, userFile, "USER NOTES")
	wt := t.TempDir()
	target := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(target, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(wt, rel)
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	return target, run(t.Context(), a, wt)
}

func requireUntouchedTarget(t *testing.T, target string) {
	t.Helper()
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "keep" {
		t.Fatalf("the link target was written: %q", raw)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o644 {
		t.Fatalf("the link target mode changed to %o", mode)
	}
}

func TestSelectMCPRejectsEmptyServerNames(t *testing.T) {
	for _, profiles := range []string{`{"worker": [null]}`, `{"worker": [""]}`, `{"worker": ["  "]}`} {
		t.Run(profiles, func(t *testing.T) {
			a := profiledAgent(t, profiles)
			_, err := a.SelectMCP(RoleWorker)
			empty, ok := errors.AsType[*EmptyProfileServerError](err)
			if !ok || empty.Role != RoleWorker {
				t.Fatalf("error = %v, want the empty server name refused for role worker", err)
			}
		})
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := gitenv.Command(t.Context(), append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func readFileOrEmpty(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestSelectMCPLeavesUnusedServersOutOfEveryRole(t *testing.T) {
	a := profiledAgent(t, `{"worker": ["alpha", "beta"]}`)
	servers := profilesServers()
	servers[1].Unused = true
	a.MCPSource = sourceOf(servers...)
	for _, role := range []string{"", RoleWorker} {
		selection, err := a.SelectMCP(role)
		if err != nil {
			t.Fatalf("role %q: %v", role, err)
		}
		if slices.Contains(selection.Kept, "beta") || slices.Contains(selection.Dropped, "beta") {
			t.Fatalf("role %q: unused beta listed as kept %v or dropped %v", role, selection.Kept, selection.Dropped)
		}
		if got := serverNames(t, documentOf(t, a, selection.Role)); slices.Contains(got, "beta") {
			t.Fatalf("role %q: unused beta written into %v", role, got)
		}
	}
}

func TestSelectMCPWithoutHomeIgnoresTheProfileFileOfTheWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, mcpProfilesFile), []byte(`{"worker": ["alpha"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	a := fixtureAgent(Agent{Name: "homeless", MCPSource: sourceOf(profilesServers()...)})
	selection, err := a.SelectMCP(RoleWorker)
	if err != nil {
		t.Fatal(err)
	}
	if selection.Applied || len(selection.Servers) != len(profilesServers()) {
		t.Fatalf("selection = %+v, want every server kept and no profile read from the working directory", selection)
	}
}
