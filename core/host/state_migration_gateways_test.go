package host

import (
	"bytes"
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func channelGatewayPlugin(kind string, fails bool) contracts.Plugin {
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryGateway},
		Gateway: func(context.Context, contracts.PluginConfig) (contracts.GatewaySet, error) {
			if fails {
				return contracts.GatewaySet{}, errors.New("unreachable")
			}
			return contracts.GatewaySet{Gateway: fakeContributor{kind: kind}}, nil
		},
	}
}

func ownerRegistryOverGateways(t *testing.T, path string, discordFails bool) error {
	t.Helper()
	plugins := []contracts.Plugin{channelGatewayPlugin("discord", discordFails), channelGatewayPlugin("slack", false), channelGatewayPlugin(kindTerminal, false)}
	hub, err := BuildHub(t.Context(), plugins, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	var gws []Deps
	for _, kind := range hub.Kinds() {
		set, _ := hub.Get(kind)
		gws = append(gws, set)
	}
	var warnings bytes.Buffer
	_, err = NewRegistry(t.Context(), clitext.NewMessages(), NewMessages(), gws, Options{Runtime: testRuntime(t), StatePath: path, Instance: IDSetting{Value: "inst"}, Warnings: &warnings, OwnsState: true, UnbuiltGateways: hub.PendingKinds()})
	return err
}

func legacyChannelSessionState(t *testing.T) string {
	t.Helper()
	return writeFormat0State(t, []map[string]any{{"name": "triage", "channelID": "1180000000000000201", "type": "thread", "cmd": "claude"}}, nil)
}

func TestTheMigrationRefusesToBindASessionWhileAConfiguredGatewayIsDown(t *testing.T) {
	path := legacyChannelSessionState(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	err = ownerRegistryOverGateways(t, path, true)
	if err == nil || !strings.Contains(err.Error(), "discord") {
		t.Fatalf("migration with discord down = %v, want a refusal naming discord", err)
	}
	if after, readErr := os.ReadFile(path); readErr != nil || !bytes.Equal(before, after) {
		t.Fatalf("a refused migration touched the state (%v):\n%s", readErr, after)
	}
}

func TestTheMigrationBindsASessionToEveryConfiguredChannelGateway(t *testing.T) {
	path := legacyChannelSessionState(t)
	if err := ownerRegistryOverGateways(t, path, false); err != nil {
		t.Fatal(err)
	}
	store, err := state.ReadState(path)
	if err != nil {
		t.Fatal(err)
	}
	sess, ok := store.FindSession("triage")
	if !ok || !slices.Equal(sess.Gateways, []string{"discord", "slack"}) {
		t.Fatalf("triage after the migration = %+v, want it bound to [discord slack]", sess)
	}
}

func TestADownGatewayDoesNotBlockTheMigrationOfAStateWithNothingToBind(t *testing.T) {
	path := writeFormat0State(t, []map[string]any{{"name": "local", "cmd": "claude", "gateways": []string{kindTerminal}}}, nil)
	if err := ownerRegistryOverGateways(t, path, true); err != nil {
		t.Fatalf("migration with discord down and no session to bind = %v, want it carried out", err)
	}
	if loadForMigration(t, path).Outdated() {
		t.Fatal("the state is still outdated after the migration")
	}
}
