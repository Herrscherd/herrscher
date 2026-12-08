package gitenv

import (
	"slices"
	"testing"
)

func TestEveryCommandVariableOfTheRepoIsReplaced(t *testing.T) {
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

func TestUploadPackOfTheRepoIsReplacedOnTheCommandLine(t *testing.T) {
	cases := []struct {
		name    string
		entries []entry
		want    string
	}{
		{"no local uploadpack passes nothing", []entry{{"global", "remote.origin.uploadpack", "g"}}, ""},
		{"a local uploadpack falls back to git-upload-pack", []entry{{"local", "remote.origin.uploadpack", "a"}}, "git-upload-pack"},
		{"a global uploadpack of the same remote is kept", []entry{{"local", "remote.origin.uploadpack", "a"}, {"global", "remote.origin.uploadpack", "g"}}, "g"},
		{"a global uploadpack of another remote is not", []entry{{"local", "remote.origin.uploadpack", "a"}, {"global", "remote.other.uploadpack", "g"}}, "git-upload-pack"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := uploadPackCommand(tc.entries); got != tc.want {
				t.Fatalf("uploadPackCommand = %q, want %q", got, tc.want)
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
