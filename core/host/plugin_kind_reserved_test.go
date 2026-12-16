package host

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func buildRegistryWithPluginCommands(t *testing.T, warnings io.Writer, extra ...contracts.Cmd) (*cli.Registry, error) {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	store := state.NewState(filepath.Join(dir, "state.json"))
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	options := Options{Runtime: testRuntime(t), StatePath: filepath.Join(dir, "state.json"), DefaultCmd: "banyan", Language: i18n.English, Warnings: warnings}
	reg, _, err := buildRegistry(ctx, Deps{}, options, store, sup, "", extra, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	return reg, err
}

func TestPluginKindReusingACoreFamilyIsSetAsideWithANotice(t *testing.T) {
	plugin := mustCmd(contracts.New("session", "channel", "read").Do(func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, nil
	}))
	var warnings bytes.Buffer
	reg, err := buildRegistryWithPluginCommands(t, &warnings, plugin)
	if err != nil {
		t.Fatalf("a plugin Kind reusing the core family session stopped the host: %v", err)
	}
	if warnings.Len() == 0 {
		t.Fatal("no notice for the plugin Kind reusing the core family session")
	}
	path, _, _, err := reg.Index().Resolve(plugin.Path)
	if err != nil {
		t.Fatal(err)
	}
	if reg.Contributed(path) {
		t.Fatalf("the refused plugin verb is registered: path %v", path)
	}
}

func TestPluginKindWithAFreshFamilyIsAccepted(t *testing.T) {
	plugin := mustCmd(contracts.New("acmeplug", "channel", "read").Do(func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, nil
	}))
	reg, err := buildRegistryWithPluginCommands(t, io.Discard, plugin)
	if err != nil {
		t.Fatalf("a plugin Kind with its own family was refused: %v", err)
	}
	path, _, taken, err := reg.Index().Resolve(plugin.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !taken || !slices.Equal(path, plugin.Path) || !reg.Contributed(path) {
		t.Fatalf("the plugin verb of its own family is not registered: path %v, taken %v", path, taken)
	}
}
