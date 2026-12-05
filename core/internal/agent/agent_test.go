package agent

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestJSONStringInnerEscapes(t *testing.T) {
	cases := map[string]string{
		`/home/me/wt`:    `/home/me/wt`,
		`C:\Users\me\wt`: `C:\\Users\\me\\wt`,
		`C:\a\b"c`:       `C:\\a\\b\"c`,
		"/tab\tpath":     `/tab\tpath`,
	}
	for in, want := range cases {
		if got := jsonStringInner(in); got != want {
			t.Errorf("jsonStringInner(%q) = %q, want %q", in, got, want)
		}
		var out string
		if err := json.Unmarshal([]byte(`"`+jsonStringInner(in)+`"`), &out); err != nil || out != in {
			t.Errorf("round-trip %q: got %q err=%v", in, out, err)
		}
	}
}

func TestMaterializeWritesFilesWithSubstitution(t *testing.T) {
	s := NewStore(t.TempDir())
	a, err := s.Create(CreateSpec{Name: "roblox", Soul: "PERSONA"})
	if err != nil {
		t.Fatal(err)
	}
	a.MCPSource = neubloxSource()
	wt := t.TempDir()
	if err = a.Materialize(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	assertMCPSubstituted(t, wt)
	assertSettingsWritten(t, wt)
	assertInstructionsWritten(t, wt)
	assertCodexConfigWritten(t, wt)
}

func assertMCPSubstituted(t *testing.T, wt string) {
	t.Helper()
	mcp, err := os.ReadFile(filepath.Join(wt, ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(mcp), "{{WORKTREE}}") {
		t.Fatalf("token not substituted:\n%s", mcp)
	}
	if !strings.Contains(string(mcp), wt) {
		t.Fatalf("worktree path not injected:\n%s", mcp)
	}
	if !json.Valid(mcp) {
		t.Fatalf("materialized .mcp.json is not valid JSON:\n%s", mcp)
	}
	if !strings.Contains(string(mcp), `"neublox"`) {
		t.Fatalf("neublox server missing:\n%s", mcp)
	}
}

func assertSettingsWritten(t *testing.T, wt string) {
	t.Helper()
	settings, err := os.ReadFile(filepath.Join(wt, ".claude", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(settings), "enableAllProjectMcpServers") {
		t.Fatalf("settings approve every project server:\n%s", settings)
	}
}

func assertInstructionsWritten(t *testing.T, wt string) {
	t.Helper()
	claude, err := os.ReadFile(filepath.Join(wt, ".claude", "CLAUDE.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(claude) != "PERSONA" {
		t.Fatalf("CLAUDE.md = %q", claude)
	}
	agents, err := os.ReadFile(filepath.Join(wt, "AGENTS.md"))
	if err != nil {
		t.Fatalf("read AGENTS.md: %v", err)
	}
	if string(agents) != "PERSONA" {
		t.Fatalf("AGENTS.md = %q", agents)
	}
}

func assertCodexConfigWritten(t *testing.T, wt string) {
	t.Helper()
	codex, err := os.ReadFile(filepath.Join(wt, ".codex", "config.toml"))
	if err != nil {
		t.Fatalf("read .codex/config.toml: %v", err)
	}
	escapedWorktree := strings.ReplaceAll(wt, `\`, `\\`)
	if !strings.Contains(string(codex), "[mcp_servers.neublox]") ||
		!strings.Contains(string(codex), `command = "neublox"`) ||
		!strings.Contains(string(codex), escapedWorktree) {
		t.Fatalf("unexpected Codex config:\n%s", codex)
	}
}

func TestMaterializeMissingHomeErrors(t *testing.T) {
	a := Agent{Name: "ghost", Home: filepath.Join(t.TempDir(), "ghost")}
	if err := a.Materialize(t.Context(), t.TempDir()); err == nil {
		t.Fatal("expected error materializing an agent with no home files")
	}
}

func TestMaterializeKeepsFreshSessionWorktreeClean(t *testing.T) {
	repo := t.TempDir()
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "t@example.com"},
		{"config", "user.name", "t"},
		{"commit", "--allow-empty", "-m", "init"},
	} {
		if out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	worktree := filepath.Join(t.TempDir(), "session")
	if out, err := exec.CommandContext(t.Context(), "git", "-C", repo, "worktree", "add", "-b", "session/test", worktree).CombinedOutput(); err != nil {
		t.Fatalf("git worktree add: %v\n%s", err, out)
	}

	store := NewStore(t.TempDir())
	a, err := store.Create(CreateSpec{Name: "roblox", Soul: "PERSONA"})
	a.MCPSource = neubloxSource()
	if err != nil {
		t.Fatal(err)
	}
	if err = a.Materialize(t.Context(), worktree); err != nil {
		t.Fatal(err)
	}

	status, err := exec.CommandContext(t.Context(), "git", "-C", worktree, "status", "--porcelain").CombinedOutput()
	if err != nil {
		t.Fatalf("git status: %v\n%s", err, status)
	}
	if len(status) != 0 {
		t.Fatalf("fresh materialized worktree is dirty:\n%s", status)
	}
	for _, path := range []string{".claude", ".codex", ".mcp.json", "AGENTS.md", ".herrscher/skills/x/SKILL.md"} {
		if out, ignoreErr := exec.CommandContext(t.Context(), "git", "-C", worktree, "check-ignore", "--quiet", "--", path).CombinedOutput(); ignoreErr != nil {
			t.Fatalf("%s is not locally ignored: %v\n%s", path, ignoreErr, out)
		}
	}
	if _, err = os.Stat(filepath.Join(worktree, ".gitignore")); !os.IsNotExist(err) {
		t.Fatalf("materialization must not create or modify project .gitignore: %v", err)
	}

	if err = os.WriteFile(filepath.Join(worktree, "user.txt"), []byte("user work"), 0o644); err != nil {
		t.Fatal(err)
	}
	status, err = exec.CommandContext(t.Context(), "git", "-C", worktree, "status", "--porcelain").CombinedOutput()
	if err != nil {
		t.Fatalf("git status after user file: %v\n%s", err, status)
	}
	if !strings.Contains(string(status), "user.txt") {
		t.Fatalf("non-owned user file must remain dirty:\n%s", status)
	}
}

func TestMaterializeWithUserProfile(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "SOUL.md"), []byte("# Soul"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "mcp.json"), []byte(`{"mcpServers":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "settings.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "USER.md"), []byte("user works at {{WORKTREE}}"), 0o644); err != nil {
		t.Fatal(err)
	}

	wt := t.TempDir()
	a := Agent{Name: "alice", Home: home, MCPSource: sourceOf()}
	if err := a.Materialize(t.Context(), wt); err != nil {
		t.Fatal(err)
	}

	user, err := os.ReadFile(filepath.Join(wt, ".claude", "USER.md"))
	if err != nil {
		t.Fatalf("read .claude/USER.md: %v", err)
	}
	if string(user) != "user works at "+wt {
		t.Fatalf("worktree token not substituted: %q", user)
	}
	claude, err := os.ReadFile(filepath.Join(wt, ".claude", "CLAUDE.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(claude), "# Soul") || !strings.Contains(string(claude), "@USER.md") {
		t.Fatalf("CLAUDE.md missing soul or import: %q", claude)
	}
	if strings.Contains(string(claude), "@.claude/USER.md") {
		t.Fatalf("CLAUDE.md uses wrong import path @.claude/USER.md: %q", claude)
	}
	agents, err := os.ReadFile(filepath.Join(wt, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(agents), "# User") || !strings.Contains(string(agents), "user works at "+wt) {
		t.Fatalf("AGENTS.md missing inlined user: %q", agents)
	}
}

func TestMaterializeWithoutUserProfileUnchanged(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "SOUL.md"), []byte("# Soul"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "mcp.json"), []byte(`{"mcpServers":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "settings.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}

	wt := t.TempDir()
	a := Agent{Name: "alice", Home: home, MCPSource: sourceOf()}
	if err := a.Materialize(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	claude, err := os.ReadFile(filepath.Join(wt, ".claude", "CLAUDE.md"))
	if err != nil {
		t.Fatal(err)
	}
	agents, err := os.ReadFile(filepath.Join(wt, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(claude) != "# Soul" || string(agents) != "# Soul" {
		t.Fatalf("no-profile output must equal soul verbatim: claude=%q agents=%q", claude, agents)
	}
	if _, err := os.Stat(filepath.Join(wt, ".claude", "USER.md")); !os.IsNotExist(err) {
		t.Fatal(".claude/USER.md must not exist without a home USER.md")
	}
}

func TestMaterializeIntoWritesTheOtherMachinesPath(t *testing.T) {
	store := NewStore(t.TempDir())
	a, err := store.Create(CreateSpec{Name: "roblox", Soul: "worktree is {{WORKTREE}}"})
	a.MCPSource = neubloxSource()
	if err != nil {
		t.Fatal(err)
	}
	stage := t.TempDir()
	if err = a.MaterializeInto(stage, "/srv/work/proj/.herrscher-sessions/inst/s1"); err != nil {
		t.Fatal(err)
	}
	buf, err := os.ReadFile(filepath.Join(stage, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(buf), "/srv/work/proj/.herrscher-sessions/inst/s1") {
		t.Fatalf("the remote path did not reach the file: %s", buf)
	}
	if strings.Contains(string(buf), stage) {
		t.Fatalf("the staging directory leaked into the file: %s", buf)
	}
}

func neubloxSource() MCPSource {
	return sourceOf(MCPServer{Name: "neublox", Type: TransportStdio, Command: "neublox", Args: []string{"serve", "--project", worktreeToken}})
}
