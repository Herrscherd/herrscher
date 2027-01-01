package host

import (
	"io"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher-contracts/ui"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/plugincmd"
)

func drawingPlugin(kind, declaration string) plugin.Plugin {
	return plugin.Plugin{
		Manifest: contracts.Manifest{Kind: kind},
		Catalog: fstest.MapFS{
			"en.json": {Data: []byte(`[{"id":"` + kind + `.label","other":"Demo"}]`)},
			"fr.json": {Data: []byte(`[{"id":"` + kind + `.label","other":"Demonstration"}]`)},
		},
		UI: fstest.MapFS{ui.DeclarationFile: {Data: []byte(declaration)}},
	}
}

func running(kind string, command ...string) plugin.Plugin {
	return drawingPlugin(kind, `{"palette":[{"id":"`+kind+`.run","label":"`+kind+`.label","run":["`+strings.Join(command, `","`)+`"]}]}`)
}

func reading(kind string, command ...string) plugin.Plugin {
	return drawingPlugin(kind, `{"widgets":[{"id":"`+kind+`.count","title":"`+kind+`.label","root":{"type":"stat","bind":{"verb":["`+strings.Join(command, `","`)+`"]}}}]}`)
}

func TestTheInterfacesSeeTheConnectorsTheDaemonHosts(t *testing.T) {
	hosted := connectorstest.New(t, "alpha").Connector()
	reg, _, err := buildRegistryWithConnectors(t, io.Discard, []*connector.Connector{hosted}, nil, plugincmd.Collected{})
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	var connectorCommand []string
	leaves := reg.Index().Leaves()
	for index := range leaves {
		if leaves[index].Path[0] == "alpha" {
			connectorCommand = leaves[index].Path
			break
		}
	}
	if connectorCommand == nil {
		t.Fatal("the hosted connector alpha registered no command")
	}
	declared := running("album", connectorCommand...)
	declared.Connector = hosted
	plugin.Default.Register(declared)
	out, err := dispatchText(t.Context(), reg, []string{"ui", "contributions"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"album"`) {
		t.Fatalf("ui contributions = %s, want the interface of album, whose connector the daemon hosts", out)
	}
}

func TestTheTextsOfTheInterfacesFollowTheLanguageOfTheirCaller(t *testing.T) {
	reg, _, err := buildRegistryWithConnectors(t, io.Discard, nil, []plugin.Plugin{drawingPlugin("album", `{}`)}, plugincmd.Collected{})
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	out, err := dispatchText(clitext.WithCallerLanguage(t.Context(), "fr"), reg, []string{"ui", "catalog"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"Demonstration"`) {
		t.Fatalf("ui catalog answered %d bytes, want the French text of album", len(out))
	}
}

func TestARejectedInterfaceReachesTheHealthReport(t *testing.T) {
	_, deps, err := buildRegistryWithConnectors(t, io.Discard, nil, []plugin.Plugin{drawingPlugin("album", `{`)}, plugincmd.Collected{})
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	rejected := rejectedInterfaces(deps.ui.Interfaces)()
	if len(rejected) != 1 || rejected[0].Kind != "album" || rejected[0].Code != contracts.CodeHealthInterfaceDeclaration {
		t.Fatalf("rejected = %+v, want album and its unreadable declaration", rejected)
	}
}

func TestThePersonOfACallerIsTheOneLinkedToIt(t *testing.T) {
	linked := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := linked.AddPerson(organisation.Person{ID: "sam", Identities: []string{"chat:sam", authz.LocalPrincipal}}); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		store     *state.State
		principal string
		want      string
	}{
		"a gateway account":                 {linked, "chat:sam", "sam"},
		"an account linked to nobody":       {linked, "chat:nobody", ""},
		"the local socket linked to sam":    {linked, authz.LocalPrincipal, "sam"},
		"the local socket linked to nobody": {state.NewState(filepath.Join(t.TempDir(), "state.json")), authz.LocalPrincipal, authz.LocalPersonID},
	} {
		t.Run(name, func(t *testing.T) {
			if got := personIn(tc.store)(authz.WithPrincipal(t.Context(), authz.Principal{ID: tc.principal})); got != tc.want {
				t.Fatalf("person = %q, want %q", got, tc.want)
			}
		})
	}
}
