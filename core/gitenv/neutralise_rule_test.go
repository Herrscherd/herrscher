package gitenv

import "testing"

func TestEveryCommandVariableOfTheRepoIsNeutralised(t *testing.T) {
	cases := []struct {
		key  string
		want string
	}{
		{"tool.probe.program", ""},
		{"tool.probe.command", ""},
		{"tool.probe.cmd", ""},
		{"tool.probe.driver", ""},
		{"tool.probe.clean", ""},
		{"tool.probe.smudge", ""},
		{"tool.probe.process", ""},
		{"tool.probe.external", ""},
		{"tool.probe.editor", ""},
		{"tool.probe.pager", ""},
		{"tool.probe.askpass", ""},
		{"tool.probe.defaultKeyCommand", ""},
		{"tool.probe.sshCommand", ""},
		{"tool.probe.gitProxy", ""},
		{"tool.probe.helper", ""},
		{"tool.probe.alternateRefsCommand", ""},
		{"tool.probe.textconv", "cat"},
		{"tool.probe.TEXTCONV", "cat"},
		{"tool.probe.fsmonitor", disabledValue},
		{"tool.probe.DefaultKeyCommand", ""},
		{"filter.probe.required", disabledValue},
		{"filter.probe.Required", disabledValue},
		{"log.showSignature", disabledValue},
		{"pager.log", disabledValue},
		{"gpg.ssh.defaultKeyCommand", ""},
		{"gpg.x509.program", ""},
		{"diff.Probe.textconv", "cat"},
		{"credential.https://example.invalid.helper", ""},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			got, ok := neutralised(setting{key: tc.key, value: "trap"})
			if !ok {
				t.Fatalf("%s was not neutralised", tc.key)
			}
			if got.key != tc.key || got.value != tc.want {
				t.Fatalf("%s neutralised to %q, want %q", got.key, got.value, tc.want)
			}
		})
	}
}

func TestPlainSettingsAreLeftAlone(t *testing.T) {
	for _, key := range []string{"user.name", "core.autocrlf", "http.proxy", "remote.origin.url", "color.ui", "filter.probe.clean-notes", "diff.probe.cachetextconv"} {
		if got, ok := neutralised(setting{key: key, value: "trap"}); ok {
			t.Errorf("%s was neutralised to %q", key, got.value)
		}
	}
}

func TestCanonicalLFSIsNotNeutralised(t *testing.T) {
	canonical := map[string]string{
		"filter.lfs.clean":    "git-lfs clean -- %f",
		"filter.lfs.smudge":   "git-lfs smudge -- %f",
		"filter.lfs.process":  "git-lfs filter-process",
		"filter.lfs.required": "true",
	}
	for key, value := range canonical {
		if _, ok := neutralised(setting{key: key, value: value}); ok {
			t.Errorf("canonical %s=%s was neutralised", key, value)
		}
	}
}
