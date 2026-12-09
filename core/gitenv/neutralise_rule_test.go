package gitenv

import (
	"os"
	"slices"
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
		{"remote.origin.uploadpack", nil},
		{"remote.origin.receivepack", []setting{{key: "remote.origin.receivepack"}, {key: "remote.origin.receivepack", value: "git-receive-pack"}}},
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
			entries: []entry{{"local", "remote.origin.receivepack", "a"}, {"worktree", "remote.origin.receivepack", "b"}},
			want:    []setting{{key: "remote.origin.receivepack"}, {key: "remote.origin.receivepack", value: "git-receive-pack"}},
		},
		{
			name:    "another remote's global value is not inherited",
			entries: []entry{{"local", "remote.origin.receivepack", "a"}, {"global", "remote.other.receivepack", "g"}},
			want:    []setting{{key: "remote.origin.receivepack"}, {key: "remote.origin.receivepack", value: "git-receive-pack"}},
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

func TestUploadPackOfThePulledRemoteIsReplacedOnTheCommandLine(t *testing.T) {
	cases := []struct {
		name    string
		entries []entry
		remote  string
		want    string
	}{
		{"no local uploadpack passes nothing", []entry{{"global", "remote.origin.uploadpack", "g"}}, "origin", ""},
		{"a local uploadpack falls back to git-upload-pack", []entry{{"local", "remote.origin.uploadpack", "a"}}, "origin", "git-upload-pack"},
		{"a global uploadpack of the same remote is kept", []entry{{"local", "remote.origin.uploadpack", "a"}, {"global", "remote.origin.uploadpack", "g"}}, "origin", "g"},
		{"the first uploadpack git reads is kept", []entry{{"local", "remote.origin.uploadpack", "a"}, {"global", "remote.origin.uploadpack", "g"}, {"command", "remote.origin.uploadpack", "c"}}, "origin", "g"},
		{"a global uploadpack of another remote is left to git", []entry{{"local", "remote.origin.uploadpack", "a"}, {"global", "remote.other.uploadpack", "g"}}, "other", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := uploadPackOf(tc.entries, tc.remote); got != tc.want {
				t.Fatalf("uploadPackOf(%s) = %q, want %q", tc.remote, got, tc.want)
			}
		})
	}
}

func TestPullRemoteIsTheOneGitPulls(t *testing.T) {
	entries := []entry{{"local", "branch.main.remote", "upstream"}}
	cases := []struct {
		name     string
		pullArgs []string
		branch   string
		want     string
	}{
		{"a positional remote wins", []string{"other", "main"}, "main", "other"},
		{"flags before the remote are skipped", []string{"--ff-only", "other"}, "main", "other"},
		{"the value of a strategy option is not the remote", []string{"-s", "ours", "other"}, "main", "other"},
		{"without a remote the branch's remote is pulled", []string{"--ff-only"}, "main", "upstream"},
		{"a branch without a remote pulls origin", []string{"--ff-only"}, "dev", "origin"},
		{"a detached head pulls origin", nil, "", "origin"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pullRemote(entries, tc.pullArgs, tc.branch); got != tc.want {
				t.Fatalf("pullRemote = %q, want %q", got, tc.want)
			}
		})
	}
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
	for _, key := range []string{"user.name", "core.autocrlf", "http.proxy", "remote.origin.url", "color.ui", "filter.probe.clean-notes", "diff.probe.cachetextconv"} {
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
