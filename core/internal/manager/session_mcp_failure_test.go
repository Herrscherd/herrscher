package manager

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestSessionMCPFailureNamesTheSessionInEachLanguage(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "english", lang: i18n.English, want: `provision the MCP servers of session "demo": boom`},
		{name: "french", lang: i18n.French, want: `provisionnement des serveurs MCP de la session "demo" : boom`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := &Handler{language: speaking(tc.lang), messages: clitext.NewMessages()}
			err := h.provisionSessionFailure("demo", errors.New("boom"))
			if got := renderNotice(t, tc.lang, err); !strings.Contains(got, tc.want) {
				t.Fatalf("notice = %q, want it to carry %q", got, tc.want)
			}
		})
	}
}
