package mcpcmd_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
)

func TestMCPImportOfATrackedFileIsATypedNotice(t *testing.T) {
	path := trackedImportFile(t, importedDocument)
	_, err := newDesk(t, setup{}).run(t, "import", args{"from": path})
	noticed, ok := errors.AsType[contracts.NoticeError](err)
	if !ok {
		t.Fatalf("err = %v carries no typed notice", err)
	}
	notice := noticed.Notice()
	if notice.Code != contracts.CodeMCPImportTracked {
		t.Fatalf("notice code = %v, want CodeMCPImportTracked", notice.Code)
	}
	if len(notice.Args) != 1 || fmt.Sprint(notice.Args[0].Value()) != path {
		t.Fatalf("notice args = %+v, want the file %s", notice.Args, path)
	}
}

func TestMCPListAnswersEachServerAndItsDefaultUse(t *testing.T) {
	desk := deskOf(t, setup{}, stdioServer("shared"), stdioServer("private"))
	if err := desk.store.SetMCPDefaultUse("shared", true); err != nil {
		t.Fatal(err)
	}
	out, err := desk.runJSON(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	var entries []struct {
		Name       string `json:"name"`
		Command    string `json:"command"`
		DefaultUse bool   `json:"default_use"`
	}
	if err := json.Unmarshal([]byte(out), &entries); err != nil {
		t.Fatalf("list is not JSON: %v\n%s", err, out)
	}
	used := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if entry.Command != absentCommand {
			t.Fatalf("entry = %+v, want its command", entry)
		}
		used[entry.Name] = entry.DefaultUse
	}
	if len(used) != 2 || !used["shared"] || used["private"] {
		t.Fatalf("default use = %v, want shared true and private false", used)
	}
}

func TestMCPListNamesWhyASignInStoppedInTheLanguageOfTheOperator(t *testing.T) {
	cases := []struct {
		lang i18n.Language
		want []string
	}{
		{lang: i18n.English, want: []string{
			"the sign in of the MCP server nettle has expired, connect it again",
			"the sign in of the MCP server linear could not be renewed because its provider did not answer, try again later",
		}},
		{lang: i18n.French, want: []string{
			"la connexion du serveur MCP nettle a expiré, reconnectez-le",
			"la connexion du serveur MCP linear n'a pas pu être renouvelée, le fournisseur n'a pas répondu, réessayez plus tard",
		}},
	}
	for _, tc := range cases {
		t.Run(tc.lang.String(), func(t *testing.T) {
			desk := deskOf(
				t, setup{lang: tc.lang},
				mcp.Record{Name: "nettle", Transport: mcp.TransportHTTP, URL: "https://nettle.example.test/mcp", Status: mcp.StatusPending, Cause: mcpregistry.CauseOAuthExpired},
				mcp.Record{Name: "linear", Transport: mcp.TransportHTTP, URL: "https://linear.example.test/mcp", Status: mcp.StatusFailed, Cause: mcpregistry.CauseOAuthUnavailable},
			)
			list, err := desk.run(t, "list", nil)
			if err != nil {
				t.Fatal(err)
			}
			requireLines(t, list, tc.want...)
		})
	}
}
