package host

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestTheHandEditedWarningNamesTheFileAndHowToRestoreIt(t *testing.T) {
	cases := []struct {
		lang i18n.Language
		want []string
	}{
		{i18n.English, []string{"s1: .mcp.json was edited by hand", "delete .mcp.json, then delete the session and create it again", "the hand edits in it are lost"}},
		{i18n.French, []string{"s1 : .mcp.json a été modifié à la main", "supprimez .mcp.json, puis supprimez la session et créez-la à nouveau", "les modifications faites à la main sont perdues"}},
	}
	for _, tc := range cases {
		var out bytes.Buffer
		warnLive(clitext.NewMessages(), &out, fixedLanguageSource(tc.lang), clitext.WarnSelfToolsHandEdited, map[string]any{clitext.ParamName: "s1", clitext.ParamVaultPath: ".mcp.json"})
		for _, want := range tc.want {
			if !strings.Contains(out.String(), want) {
				t.Fatalf("the %s warning = %q, want it to contain %q", tc.lang, out.String(), want)
			}
		}
	}
}
