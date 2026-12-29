package host

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/selftools"
)

func specNamed(t *testing.T, specs []command.Spec, path string) command.Spec {
	t.Helper()
	for _, spec := range specs {
		if strings.Join(spec.Path, " ") == path {
			return spec
		}
	}
	t.Fatalf("commands --json over the hub omits %q", path)
	return command.Spec{}
}

func overTheHub(t *testing.T, reg *cli.Registry) asOperator {
	t.Helper()
	hub := authzHubOver(t, authzState(t, nil, nil), reg)
	return asOperator{disp: hub, lang: func() i18n.Language { return i18n.English }, messages: clitext.NewMessages()}
}

func TestCommandsJSONOverTheHubDecodesAsSpecs(t *testing.T) {
	reg := productionRegistry(t)
	out, err := overTheHub(t, reg).Dispatch(t.Context(), []string{"commands", "--json"})
	if err != nil {
		t.Fatalf("commands --json over the hub: %v", err)
	}
	var specs []command.Spec
	if err = json.Unmarshal([]byte(out), &specs); err != nil {
		t.Fatalf("commands --json does not decode as []command.Spec: %v", err)
	}

	deleteAgent := specNamed(t, specs, "agent delete")
	if deleteAgent.Effect != contracts.EffectWrite {
		t.Fatalf("agent delete effect = %v, want %v: the mounted leaf's effect is lost in Registry.Specs", deleteAgent.Effect, contracts.EffectWrite)
	}
	if len(deleteAgent.Params) != 1 {
		t.Fatalf("agent delete params = %+v, want the single name operand", deleteAgent.Params)
	}
	name := deleteAgent.Params[0]
	if name.Name != "name" || !name.Required || !name.Value {
		t.Fatalf("agent delete name = %+v, want required and value-carrying: localizedParams drops Value", name)
	}
}

func TestCommandsHelpIsTranslatedOnTheWire(t *testing.T) {
	reg := productionRegistry(t)
	specs, err := reg.Specs(i18n.French)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(specs)
	if err != nil {
		t.Fatal(err)
	}
	var decoded []command.Spec
	if err = json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	path := []string{"agent", "delete"}
	want, err := clitext.Text(i18n.French, clitext.CommandHelpKey(path), nil)
	if err != nil {
		t.Fatalf("french text: %v", err)
	}
	english, err := clitext.Text(i18n.English, clitext.CommandHelpKey(path), nil)
	if err != nil {
		t.Fatalf("english text: %v", err)
	}
	if want == english {
		t.Fatal("the french and english help of agent delete are identical, the test proves nothing")
	}
	if got := specNamed(t, decoded, "agent delete").Help; got != want {
		t.Fatalf("agent delete help in french = %q, want %q", got, want)
	}
}

func TestSelftoolsBuildsTheRequiredToolFromTheHub(t *testing.T) {
	reg := productionRegistry(t)
	var out bytes.Buffer
	server := selftools.NewServer(overTheHub(t, reg), "test", selftools.ExposureAll)
	if err := server.Serve(t.Context(), strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`+"\n"), &out); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	var reply struct {
		Result struct {
			Tools []struct {
				Name        string `json:"name"`
				InputSchema struct {
					Required []string `json:"required"`
				} `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
		t.Fatalf("tools/list did not answer JSON: %v", err)
	}
	for _, tool := range reply.Result.Tools {
		if tool.Name != "agent_delete" {
			continue
		}
		if !slices.Equal(tool.InputSchema.Required, []string{"name"}) {
			t.Fatalf("agent_delete requires %v, want [name]", tool.InputSchema.Required)
		}
		return
	}
	t.Fatal("tools/list over the hub builds no agent_delete tool")
}

func TestEveryPublishedParamSaysHowItsValueIsRedacted(t *testing.T) {
	reg := productionRegistry(t)
	specs, err := reg.Specs(i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	seen := make(map[bool]bool)
	for _, spec := range specs {
		for _, param := range spec.Params {
			masked, _ := goldenProbeShape(reg, spec.Path, param.Name)
			seen[masked] = true
			if plain := param.Shown == command.ShownPlain; plain == masked {
				t.Errorf("%s --%s is published as %v, its rendering is masked: %t", strings.Join(spec.Path, " "), param.Name, param.Shown, masked)
			}
		}
	}
	if !seen[true] || !seen[false] {
		t.Fatalf("masked and plain params seen = %v, want both", seen)
	}
}
