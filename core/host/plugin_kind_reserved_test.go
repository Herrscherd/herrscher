package host

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/plugincmd"
)

func pluginKindFamily(t *testing.T, kind string) plugincmd.Family {
	t.Helper()
	read := contracts.Leaf(mustName(t, "read"), contracts.EffectRead, func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.DataResult("ok"), nil
	}).Access(contracts.ResourceConnection)
	return plugincmd.Family{Kind: kind, Node: contracts.Family(mustName(t, kind), contracts.RoleOperator, read)}
}

func buildRegistryWithPluginFamilies(t *testing.T, warnings io.Writer, families ...plugincmd.Family) (*cli.Registry, error) {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	store := state.NewState(filepath.Join(dir, "state.json"))
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	options := Options{Runtime: testRuntime(t), StatePath: filepath.Join(dir, "state.json"), DefaultCmd: "banyan", Language: i18n.English, Warnings: warnings, GatewayCommands: plugincmd.Collected{Families: families}}
	reg, _, err := buildTestRegistry(ctx, options, store, sup, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil))
	return reg, err
}

func TestPluginKindReusingACoreFamilyIsSetAsideWithANotice(t *testing.T) {
	var warnings bytes.Buffer
	reg, err := buildRegistryWithPluginFamilies(t, &warnings, pluginKindFamily(t, "session"))
	if err != nil {
		t.Fatalf("a plugin Kind reusing the core family session stopped the host: %v", err)
	}
	if warnings.Len() == 0 {
		t.Fatal("no notice for the plugin Kind reusing the core family session")
	}
	if reg.Contributed([]string{"session", "read"}) {
		t.Fatal("the refused plugin verb is registered under the core family session")
	}
}

func TestPluginKindWithAFreshFamilyIsAccepted(t *testing.T) {
	reg, err := buildRegistryWithPluginFamilies(t, io.Discard, pluginKindFamily(t, "acmeplug"))
	if err != nil {
		t.Fatalf("a plugin Kind with its own family was refused: %v", err)
	}
	if !reg.Contributed([]string{"acmeplug", "read"}) {
		t.Fatal("the plugin verb of its own family is not registered")
	}
}
