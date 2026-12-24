package host

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/organisation"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
)

func TestListMessagesNameEveryValueOfTheirSource(t *testing.T) {
	cases := []struct {
		name   string
		key    clitext.Key
		param  string
		values []string
	}{
		{"connection request level", clitext.HostFaultConnectionRequestLevel, clitext.ParamChoices, connection.LevelNames()},
		{"connection share level", clitext.HostFaultConnectionShareLevel, clitext.ParamChoices, connection.LevelNames()},
		{"risk answer", clitext.HostFaultRiskUnreadable, clitext.ParamChoices, riskNames()},
		{"checkpoint what", clitext.HostFaultWhatInvalid, clitext.ParamChoices, whatValues()},
		{"org role", clitext.HostFaultOrgRoleInvalid, clitext.ParamChoices, organisation.RoleNames()},
	}
	for _, tc := range cases {
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			text, err := clitext.Text(lang, tc.key, clitext.Params{tc.param: clitext.Choices(tc.values)})
			if err != nil {
				t.Fatalf("%s in %v: %v", tc.name, lang, err)
			}
			for _, value := range tc.values {
				if !strings.Contains(text, value) {
					t.Fatalf("%s in %v: %q misses the value %q of its source", tc.name, lang, text, value)
				}
			}
		}
	}
}
