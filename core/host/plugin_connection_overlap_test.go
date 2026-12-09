package host

import (
	"bytes"
	"context"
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
	options := Options{Runtime: testRuntime(t), StatePath: filepath.Join(dir, "state.json"), DefaultCmd: "claude", Language: lang, Warnings: warnings}
	reg, _, err := buildRegistry(ctx, Deps{}, options, store, sup, "", nil, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	return reg, err
}

func TestAPluginMemoryVerbOverlappingAHostConnectionVerbIsLeftOutAndTheHostStarts(t *testing.T) {
	cases := []struct {
		lang i18n.Language
		want string
	}{{i18n.French, "famille"}, {i18n.English, "core command family"}}
	for _, tc := range cases {
		var warnings bytes.Buffer
		keyed := neutralMemoryVerbAt([]string{"connection", "add", "--key"}, neutralKeyedReadAccess())
		reg, err := buildRegistryWithPluginMemoryVerbs(t, tc.lang, &warnings, keyed)
		if err != nil {
			t.Fatalf("%s: the host did not start: %v", tc.lang, err)
		}
		if !strings.Contains(warnings.String(), tc.want) {
			t.Fatalf("%s: no notice for the overlapping plugin verb: %q", tc.lang, warnings.String())
		}
		path, _, taken := reg.Resolve([]string{"connection", "add", "--key", "x"})
		if !taken || !slices.Equal(path, []string{"connection", "add"}) || reg.Contributed(path) {
			t.Fatalf("%s: the host connection add is not the verb that runs: path %v, taken %v", tc.lang, path, taken)
		}
		st := authzState(t, []state.Session{{Name: "revue"}}, map[string]string{"session:revue": "steward"})
		h := testHub(t, &hub{messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, live: make(map[string]liveSession)})
		if _, err := h.authorize(withSessionPrincipal(context.Background(), "revue"), []string{"connection", "add", "--key", "x"}); err == nil {
			t.Fatalf("%s: a steward ran the host connection add through the overlapping plugin verb", tc.lang)
		}
	}
}

func TestAPluginContributedConnectionVerbIsSetAsideAndTheHostVerbKeepsItsLevel(t *testing.T) {
	plugin := contracts.New("connection", "add", "--key").Access(contracts.ResourceFolder, contracts.LevelRead).Do(nil)
	var warnings bytes.Buffer
	reg, err := buildRegistryWithPluginCommands(t, &warnings, plugin)
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	if warnings.Len() == 0 {
		t.Fatal("no notice for the plugin verb under the core family connection")
	}
	path, _, taken := reg.Resolve([]string{"connection", "add", "--key", "x"})
	if !taken || !slices.Equal(path, []string{"connection", "add"}) || reg.Contributed(path) {
		t.Fatalf("the host connection add is not the verb that runs: path %v, taken %v", path, taken)
	}
}

func TestTwoPluginContributedVerbsOverlappingAreSetAsideWithANotice(t *testing.T) {
	first := contracts.New("acme", "keyed").Do(nil)
	second := contracts.New("acme", "keyed", "--key").Do(nil)
	var warnings bytes.Buffer
	reg, err := buildRegistryWithPluginCommands(t, &warnings, first, second)
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	if warnings.Len() == 0 {
		t.Fatal("no notice for the overlapping plugin verb")
	}
	path, _, taken := reg.Resolve([]string{"acme", "keyed", "--key", "x"})
	if !taken || !slices.Equal(path, []string{"acme", "keyed"}) || !reg.Contributed(path) {
		t.Fatalf("the first plugin verb is not the one that runs: path %v, taken %v", path, taken)
	}
}

func TestPluginMemoryVerbInAHostFamilyIsSetAsideWithANotice(t *testing.T) {
	var warnings bytes.Buffer
	reserved := neutralMemoryVerbAt([]string{"connection", "frob"}, neutralKeyedReadAccess())
	reg, err := buildRegistryWithPluginMemoryVerbs(t, i18n.English, &warnings, reserved)
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	if !strings.Contains(warnings.String(), "core command family") {
		t.Fatalf("no notice for the plugin memory verb in the core family connection: %q", warnings.String())
	}
	if path, _, taken := reg.Resolve([]string{"connection", "frob"}); taken && slices.Equal(path, []string{"connection", "frob"}) {
		t.Fatal("the plugin memory verb in the core family connection was admitted")
	}
}

func TestHostVerbsRegisterBeforePluginVerbsOnEveryChannel(t *testing.T) {
	var warnings bytes.Buffer
	keyed := neutralMemoryVerbAt([]string{"connection", "add", "--key"}, neutralKeyedReadAccess())
	memoryReg, err := buildRegistryWithPluginMemoryVerbs(t, i18n.English, &warnings, keyed)
	if err != nil {
		t.Fatalf("the host did not start on the memory channel: %v", err)
	}
	plugin := contracts.New("connection", "add", "--key").Access(contracts.ResourceFolder, contracts.LevelRead).Do(nil)
	contributedReg, err := buildRegistryWithPluginCommands(t, &warnings, plugin)
	if err != nil {
		t.Fatalf("the host did not start on the contributed channel: %v", err)
	}
	for _, reg := range []*cli.Registry{memoryReg, contributedReg} {
		path, _, taken := reg.Resolve([]string{"connection", "add", "--key", "x"})
		if !taken || !slices.Equal(path, []string{"connection", "add"}) || reg.Contributed(path) {
			t.Fatalf("a plugin verb displaced the host verb: path %v, taken %v", path, taken)
		}
	}
}
