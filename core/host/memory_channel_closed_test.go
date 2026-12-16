package host

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func buildRegistryWithPluginMemoryVerbs(t *testing.T, lang i18n.Language, warnings io.Writer, verbs ...contracts.MemoryVerb) (*cli.Registry, error) {
	t.Helper()
	return buildRegistryWithMemoryVerbsAndCommands(t, lang, warnings, verbs, nil)
}

func buildRegistryWithMemoryVerbsAndCommands(t *testing.T, lang i18n.Language, warnings io.Writer, verbs []contracts.MemoryVerb, extra []contracts.Cmd) (*cli.Registry, error) {
	t.Helper()
	reg, _, err := buildRegistryWithConnectors(t, lang, warnings, nil, verbs, extra)
	return reg, err
}

func buildRegistryWithConnectors(t *testing.T, lang i18n.Language, warnings io.Writer, connectors []*contracts.Connector, verbs []contracts.MemoryVerb, extra []contracts.Cmd) (*cli.Registry, hostDeps, error) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Default.Register(contracts.Plugin{
		Manifest:    contracts.Manifest{Kind: "keyed-verbs", Category: contracts.CategoryOrchestrator},
		MemoryVerbs: verbs,
	})
	ctx := t.Context()
	dir := t.TempDir()
	store := state.NewState(filepath.Join(dir, "state.json"))
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	options := Options{Runtime: testRuntime(t), StatePath: filepath.Join(dir, "state.json"), DefaultCmd: "banyan", Language: lang, Warnings: warnings, Connectors: connectors}
	return buildRegistry(ctx, Deps{}, options, store, sup, "", extra, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
}

func TestAPluginMemoryVerbOutsideTheOpenFamiliesIsSetAsideWithItsOwnNotice(t *testing.T) {
	cases := []struct {
		lang i18n.Language
		want string
	}{{i18n.French, "n'admet que les familles memory et skill"}, {i18n.English, "only admits the memory and skill families"}}
	for _, tc := range cases {
		var warnings bytes.Buffer
		verb := neutralMemoryVerbAt([]string{"acme", "keyed", "--key"}, neutralKeyedReadAccess())
		reg, err := buildRegistryWithPluginMemoryVerbs(t, tc.lang, &warnings, verb)
		if err != nil {
			t.Fatalf("%s: the host did not start: %v", tc.lang, err)
		}
		if !strings.Contains(warnings.String(), tc.want) {
			t.Fatalf("%s: no notice for the memory verb outside the open families: %q", tc.lang, warnings.String())
		}
		path, _, taken, err := reg.Index().Resolve([]string{"acme", "keyed", "--key", "x"})
		if err != nil {
			t.Fatal(err)
		}
		if taken && slices.Equal(path, []string{"acme", "keyed"}) {
			t.Fatalf("%s: the memory verb outside the open families was admitted", tc.lang)
		}
	}
}

func TestAPluginMemoryVerbClaimingAGatewayVerbIsSetAsideInEitherDeclarationOrder(t *testing.T) {
	keyed := neutralMemoryVerbAt([]string{"acme", "keyed"}, neutralKeyedReadAccess())
	gateway := mustCmd(contracts.New("acme", "keyed").Access(contracts.ResourceFolder, contracts.LevelAdmin).Do(nil))
	for _, memoryFirst := range []bool{true, false} {
		msgs := newHostMessages()
		reg := cli.NewRegistry(clitext.NewMessages())
		var memoryErr, gatewayErr error
		if memoryFirst {
			memoryErr = addPluginMemoryVerbs(reg, msgs, []contracts.MemoryVerb{keyed})
			gatewayErr = addContributedVerbs(msgs, reg, []contracts.Cmd{gateway}, nil)
		} else {
			gatewayErr = addContributedVerbs(msgs, reg, []contracts.Cmd{gateway}, nil)
			memoryErr = addPluginMemoryVerbs(reg, msgs, []contracts.MemoryVerb{keyed})
		}
		if gatewayErr != nil {
			t.Fatalf("memoryFirst=%v: the gateway verb was refused: %v", memoryFirst, gatewayErr)
		}
		if _, closed := errors.AsType[*pluginMemoryFamilyError](memoryErr); !closed {
			t.Fatalf("memoryFirst=%v: the memory verb claiming a gateway verb was not set aside: %v", memoryFirst, memoryErr)
		}
		path, _, taken, err := reg.Index().Resolve([]string{"acme", "keyed"})
		if err != nil {
			t.Fatal(err)
		}
		if !taken || !reg.Contributed(path) {
			t.Fatalf("memoryFirst=%v: the gateway verb is not the one that runs: path %v, taken %v", memoryFirst, path, taken)
		}
		assertDeclaredAdminLevel(t, reg, path)
	}
}

func TestAPluginMemoryVerbClaimingAGatewayVerbAtStartupKeepsTheGatewayLevel(t *testing.T) {
	keyed := neutralMemoryVerbAt([]string{"acme", "keyed"}, neutralKeyedReadAccess())
	gateway := mustCmd(contracts.New("acme", "keyed").Access(contracts.ResourceFolder, contracts.LevelAdmin).Do(nil))
	var warnings bytes.Buffer
	reg, err := buildRegistryWithMemoryVerbsAndCommands(t, i18n.English, &warnings, []contracts.MemoryVerb{keyed}, []contracts.Cmd{gateway})
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	if !strings.Contains(warnings.String(), "only admits the memory and skill families") {
		t.Fatalf("no notice for the memory verb claiming a gateway verb: %q", warnings.String())
	}
	path, _, taken, err := reg.Index().Resolve([]string{"acme", "keyed"})
	if err != nil {
		t.Fatal(err)
	}
	if !taken || !reg.Contributed(path) {
		t.Fatalf("the gateway verb is not the one that runs: path %v, taken %v", path, taken)
	}
	assertDeclaredAdminLevel(t, reg, path)
}

func TestTwoPluginMemoryVerbsOverlappingInAnOpenFamilyFirstDeclaredWins(t *testing.T) {
	first := neutralMemoryVerbAt([]string{"memory", "probe"}, adminAccess())
	second := neutralMemoryVerbAt([]string{"memory", "probe", "--key"}, neutralKeyedReadAccess())
	for _, order := range [][]contracts.MemoryVerb{{first, second}, {second, first}} {
		reg := cli.NewRegistry(clitext.NewMessages())
		err := addPluginMemoryVerbs(reg, newHostMessages(), order)
		overlap, refused := errors.AsType[*pluginPathOverlapError](err)
		if !refused {
			t.Fatalf("the later declaration was not refused as an overlap: %v", err)
		}
		winner := strings.Join(order[0].Cmd.Path, " ")
		if overlap.Existing != winner || overlap.Path != strings.Join(order[1].Cmd.Path, " ") {
			t.Fatalf("refused %q over %q, want the first declared %q to win", overlap.Path, overlap.Existing, winner)
		}
	}
}

func TestTheOrchestratorMemoryAndSkillVerbsAreStillAdmitted(t *testing.T) {
	var warnings bytes.Buffer
	restore := neutralMemoryVerbAt([]string{"memory", "restore"}, adminAccess())
	approve := neutralMemoryVerbAt([]string{"skill", "approve"}, adminAccess())
	reg, err := buildRegistryWithPluginMemoryVerbs(t, i18n.English, &warnings, restore, approve)
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	if warnings.Len() != 0 {
		t.Fatalf("an orchestrator memory or skill verb was set aside: %q", warnings.String())
	}
	for _, path := range [][]string{{"memory", "restore"}, {"skill", "approve"}} {
		got, _, taken, err := reg.Index().Resolve(path)
		if err != nil {
			t.Fatal(err)
		}
		if !taken || !slices.Equal(got, path) || !reg.Contributed(got) {
			t.Fatalf("%v is not the plugin verb that runs: path %v, taken %v", path, got, taken)
		}
		assertDeclaredAdminLevel(t, reg, path)
	}
}
