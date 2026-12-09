package gitenv

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestEveryCommandVariableOfTheRepoIsReplaced(t *testing.T) {
	clearSSHEnvironment(t)
	cases := []struct {
		key  string
		want []setting
	}{
		{"tool.probe.program", []setting{{key: "tool.probe.program"}}},
		{"tool.probe.command", []setting{{key: "tool.probe.command"}}},
		{"tool.probe.cmd", []setting{{key: "tool.probe.cmd"}}},
		{"tool.probe.driver", []setting{{key: "tool.probe.driver"}}},
		{"tool.probe.clean", []setting{{key: "tool.probe.clean"}}},
		{"tool.probe.smudge", []setting{{key: "tool.probe.smudge"}}},
		{"tool.probe.process", []setting{{key: "tool.probe.process"}}},
		{"tool.probe.external", []setting{{key: "tool.probe.external"}}},
		{"tool.probe.editor", []setting{{key: "tool.probe.editor"}}},
		{"tool.probe.askpass", []setting{{key: "tool.probe.askpass"}}},
		{"tool.probe.gitProxy", []setting{{key: "tool.probe.gitProxy"}}},
		{"tool.probe.helper", []setting{{key: "tool.probe.helper"}}},
		{"tool.probe.alternateRefsCommand", []setting{{key: "tool.probe.alternateRefsCommand"}}},
		{"tool.probe.DefaultKeyCommand", []setting{{key: "tool.probe.DefaultKeyCommand"}}},
		{"gpg.ssh.defaultKeyCommand", []setting{{key: "gpg.ssh.defaultKeyCommand"}}},
		{"gpg.x509.program", []setting{{key: "gpg.x509.program"}}},
		{"credential.https://example.invalid.helper", []setting{{key: "credential.https://example.invalid.helper"}}},
		{"remote.origin.vcs", []setting{{key: "remote.origin.vcs"}}},
		{"core.sshCommand", []setting{{key: "core.sshCommand"}, {key: "core.sshCommand", value: "ssh"}}},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			got := neutralisedSettings([]entry{{scope: "local", key: tc.key, value: "repo"}})
			if !slices.Equal(got, tc.want) {
				t.Fatalf("local %s gives %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

func TestFixedSettingsOfTheRepoAreSwitchedOff(t *testing.T) {
	cases := []struct {
		key  string
		want string
	}{
		{"pager.log", disabledValue},
		{"log.showSignature", disabledValue},
		{"filter.probe.required", disabledValue},
		{"core.fsmonitor", disabledValue},
		{"diff.Probe.textconv", "cat"},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			got := neutralisedSettings([]entry{{scope: "local", key: tc.key, value: "trap"}})
			if !slices.Equal(got, []setting{{key: tc.key, value: tc.want}}) {
				t.Fatalf("local %s gives %v, want %s", tc.key, got, tc.want)
			}
		})
	}
}

func TestReplacementTakesTheValueGitWouldUseWithoutTheRepo(t *testing.T) {
	clearSSHEnvironment(t)
	const ssh = "core.sshCommand"
	const helper = "credential.helper"
	cases := []struct {
		name    string
		entries []entry
		want    []setting
	}{
		{
			name:    "global value is kept",
			entries: []entry{{"local", ssh, "repo"}, {"global", ssh, "global-ssh"}},
			want:    []setting{{key: ssh}, {key: ssh, value: "global-ssh"}},
		},
		{
			name:    "command-line value is kept",
			entries: []entry{{"local", ssh, "repo"}, {"command", ssh, "cmd-ssh"}},
			want:    []setting{{key: ssh}, {key: ssh, value: "cmd-ssh"}},
		},
		{
			name:    "repo value alone falls back to the git default",
			entries: []entry{{"local", ssh, "repo"}},
			want:    []setting{{key: ssh}, {key: ssh, value: "ssh"}},
		},
		{
			name:    "several helpers keep their order after the reset",
			entries: []entry{{"local", helper, "repo"}, {"global", helper, "h1"}, {"global", helper, "h2"}},
			want:    []setting{{key: helper}, {key: helper, value: "h1"}, {key: helper, value: "h2"}},
		},
		{
			name:    "system helpers come before global ones",
			entries: []entry{{"local", helper, "repo"}, {"system", helper, "s"}, {"global", helper, "g"}},
			want:    []setting{{key: helper}, {key: helper, value: "s"}, {key: helper, value: "g"}},
		},
		{
			name:    "a key set in both repo scopes is reset once",
			entries: []entry{{"local", "tool.probe.program", "a"}, {"worktree", "tool.probe.program", "b"}},
			want:    []setting{{key: "tool.probe.program"}},
		},
		{
			name:    "another key's global value is not inherited",
			entries: []entry{{"local", "tool.probe.helper", "a"}, {"global", "tool.other.helper", "g"}},
			want:    []setting{{key: "tool.probe.helper"}},
		},
		{
			name:    "a global setting alone emits nothing",
			entries: []entry{{"global", ssh, "global-ssh"}},
			want:    nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := neutralisedSettings(tc.entries)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSubmoduleUpdateCommandOfTheRepoIsReplaced(t *testing.T) {
	const key = "submodule.sub.update"
	cases := []struct {
		name    string
		entries []entry
		want    []setting
	}{
		{
			name:    "a local command falls back to checkout",
			entries: []entry{{"local", key, "!touch marker"}},
			want:    []setting{{key: key, value: "checkout"}},
		},
		{
			name:    "a local command is replaced by the global mode",
			entries: []entry{{"local", key, "!touch marker"}, {"global", key, "rebase"}},
			want:    []setting{{key: key, value: "rebase"}},
		},
		{
			name:    "a local mode that is not a command is kept",
			entries: []entry{{"local", key, "rebase"}},
			want:    nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := neutralisedSettings(tc.entries)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLocalTransportProgramIsRefusedWhicheverRemoteItNames(t *testing.T) {
	cases := []struct {
		name    string
		verb    string
		entries []entry
		want    string
	}{
		{"a local uploadpack of origin", "fetch", []entry{{"local", "remote.origin.uploadpack", "a"}}, "remote.origin.uploadpack"},
		{"a worktree uploadpack of another remote", "fetch", []entry{{"worktree", "remote.other.uploadpack", "a"}}, "remote.other.uploadpack"},
		{"a local core.gitproxy", "fetch", []entry{{"local", "core.gitproxy", "a"}}, "core.gitproxy"},
		{"a local receivepack of origin on push", "push", []entry{{"local", "remote.origin.receivepack", "a"}}, "remote.origin.receivepack"},
		{"a local receivepack is not run by fetch", "fetch", []entry{{"local", "remote.origin.receivepack", "a"}}, ""},
		{"a global uploadpack is left to git", "fetch", []entry{{"global", "remote.origin.uploadpack", "g"}}, ""},
		{"a global gitproxy is left to git", "fetch", []entry{{"global", "core.gitproxy", "g"}}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := refuseLocalTransportProgram(tc.verb, tc.entries)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			var refusal UploadPackRefusalError
			if !errors.As(err, &refusal) || refusal.Key != tc.want {
				t.Fatalf("refuseLocalTransportProgram = %v, want a refusal naming %s", err, tc.want)
			}
		})
	}
}

func TestSubmoduleUpdateModeIsTheLastOneGitReads(t *testing.T) {
	const key = "submodule.sub.update"
	global := filepath.Join(t.TempDir(), "global.cfg")
	if err := os.WriteFile(global, []byte("[submodule \"sub\"]\n\tupdate = checkout\n\tupdate = rebase\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo := t.TempDir()
	gitOutput(t, repo, "init", "-q")
	gitOutput(t, repo, "config", key, "!touch marker")
	want := gitOutput(t, t.TempDir(), "config", "--global", "--get", key)
	entries, err := listEntries(t.Context(), repo, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := neutralisedSettings(entries)
	if !slices.Equal(got, []setting{{key: key, value: want}}) {
		t.Fatalf("got %v, want the mode git reads from the global configuration: %q", got, want)
	}
}

func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

func TestSSHFallbackKeepsTheOperatorsGitSSH(t *testing.T) {
	cases := []struct {
		name       string
		gitSSH     string
		gitSSHCmd  string
		hasSSHCmd  bool
		wantSSHCmd string
	}{
		{name: "no variable gives ssh", wantSSHCmd: "ssh"},
		{name: "GIT_SSH is quoted for the shell", gitSSH: "/opt/my tools/it's-ssh", wantSSHCmd: `'/opt/my tools/it'\''s-ssh'`},
		{name: "GIT_SSH_COMMAND wins over GIT_SSH", gitSSH: "/opt/ssh", gitSSHCmd: "ssh -v", hasSSHCmd: true, wantSSHCmd: "ssh"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearSSHEnvironment(t)
			if tc.gitSSH != "" {
				t.Setenv("GIT_SSH", tc.gitSSH)
			}
			if tc.hasSSHCmd {
				t.Setenv("GIT_SSH_COMMAND", tc.gitSSHCmd)
			}
			if got := defaultValue("core.sshCommand"); got != tc.wantSSHCmd {
				t.Fatalf("defaultValue = %q, want %q", got, tc.wantSSHCmd)
			}
		})
	}
}

func TestPlainSettingsAreLeftAlone(t *testing.T) {
	for _, key := range []string{"user.name", "core.autocrlf", "http.proxy", "remote.origin.url", "remote.origin.receivepack", "color.ui", "filter.probe.clean-notes", "diff.probe.cachetextconv"} {
		t.Run(key, func(t *testing.T) {
			if got := neutralisedSettings([]entry{{scope: "local", key: key, value: "x"}}); len(got) != 0 {
				t.Fatalf("local %s was neutralised: %v", key, got)
			}
		})
	}
}

func TestCanonicalLFSIsNotNeutralised(t *testing.T) {
	canonical := []entry{
		{"local", "filter.lfs.clean", "git-lfs clean -- %f"},
		{"local", "filter.lfs.smudge", "git-lfs smudge -- %f"},
		{"local", "filter.lfs.process", "git-lfs filter-process"},
		{"local", "filter.lfs.required", "true"},
	}
	for _, current := range canonical {
		if got := neutralisedSettings([]entry{current}); len(got) != 0 {
			t.Fatalf("canonical LFS %s was neutralised: %v", current.key, got)
		}
	}
	if got := neutralisedSettings([]entry{{"local", "filter.lfs.clean", "evil"}}); len(got) == 0 {
		t.Fatal("a non-canonical LFS clean was not neutralised")
	}
}

func clearSSHEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{"GIT_SSH", "GIT_SSH_COMMAND"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
}
