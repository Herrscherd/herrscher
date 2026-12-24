package host

import (
	"strings"
	"testing"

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
		{"org role", clitext.HostFaultOrgRoleInvalid, clitext.ParamChoices, orgRoleNames()},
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

func TestOrgRoleErrorNamesEveryWordTheVerbAccepts(t *testing.T) {
	_, err := orgRoleOf(clitext.NewMessages(), "intrus")
	if err == nil {
		t.Fatal("an unknown role word must be refused")
	}
	for _, entry := range orgRoleWords() {
		if _, parseErr := orgRoleOf(clitext.NewMessages(), entry.word); parseErr != nil {
			t.Fatalf("the verb refuses %q, which it should accept: %v", entry.word, parseErr)
		}
		if !strings.Contains(err.Error(), entry.word) {
			t.Fatalf("refusal %q does not name the accepted word %q", err.Error(), entry.word)
		}
	}
}
