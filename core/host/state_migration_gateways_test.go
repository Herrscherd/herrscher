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
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type forumOutcome int

const (
	forumBuilds forumOutcome = iota
	forumFails
	forumUnconfigured
)

func channelGatewayPlugin(kind string, fails bool) contracts.Plugin {
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryGateway},
		Gateway: func(context.Context, contracts.PluginConfig) (contracts.GatewaySet, error) {
			if fails {
				return contracts.GatewaySet{}, errors.New("401 unauthorized")
			}
			return contracts.GatewaySet{Gateway: fakeContributor{kind: kind}}, nil
		},
	}
}

func forumPlugin(outcome forumOutcome) contracts.Plugin {
	plugin := channelGatewayPlugin("forum", outcome == forumFails)
	if outcome == forumUnconfigured {
		plugin.Manifest.Config = []contracts.Setting{{Key: "token", Env: "FORUM_TOKEN", Required: true}}
	}
	return plugin
}

func builtHub(t *testing.T, plugins ...contracts.Plugin) (*GatewayHub, []Deps) {
	t.Helper()
	hub, err := BuildHub(t.Context(), plugins, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	var gws []Deps
	for _, kind := range hub.Kinds() {
		set, _ := hub.Get(kind)
		gws = append(gws, set)
	}
	return hub, gws
}

func forumChatTerminal(outcome forumOutcome) []contracts.Plugin {
	return []contracts.Plugin{forumPlugin(outcome), channelGatewayPlugin("chat", false), channelGatewayPlugin(kindTerminal, false)}
}

func promptRegistryOverGateways(t *testing.T, path string, plugins []contracts.Plugin) (*cli.Registry, error) {
	t.Helper()
	hub, gws := builtHub(t, plugins...)
	var warnings bytes.Buffer
	return NewRegistry(t.Context(), clitext.NewMessages(), NewMessages(), gws, Options{
		Runtime: testRuntime(t), StatePath: path, Instance: IDSetting{Value: "inst"}, Warnings: &warnings, OwnsState: true,
		UnbuiltGateways: hub.PendingKinds(), GatewayFailures: append(hub.Failures(), hub.Unconfigured()...), GatewayKinds: pluginKinds(plugins),
	})
}

func pluginKinds(plugins []contracts.Plugin) []string {
	kinds := make([]string, 0, len(plugins))
	for idx := range plugins {
		kinds = append(kinds, plugins[idx].Manifest.Kind)
	}
	return kinds
}

func serveMigrationOverGateways(t *testing.T, path string, plugins []contracts.Plugin) (string, error) {
	t.Helper()
	hub, gws := builtHub(t, plugins...)
	announcer, out, _ := recordingAnnouncer()
	options := Options{
		Runtime: testRuntime(t), StatePath: path, Instance: IDSetting{Value: "inst"},
		UnbuiltGateways: hub.PendingKinds(), GatewayFailures: hub.Failures(), GatewayKinds: pluginKinds(plugins),
	}.withDefaultGateways(gws)
	_, claim, err := loadHubState(t.Context(), newHostMessages(), announcer, options)
	claim.drop()
	return out.String(), err
}

func legacyChannelSessionState(t *testing.T) string {
	t.Helper()
	return writeFormat0State(t, []map[string]any{{"name": "triage", "channelID": "1180000000000000201", "type": "thread", "cmd": "claude"}}, nil)
}

func assertStateUntouched(t *testing.T, path string, before []byte) {
	t.Helper()
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("a refused migration touched the state (%v):\n%s", err, after)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func boundSession(t *testing.T, path, name string) state.Session {
	t.Helper()
	store, err := state.ReadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if store.Outdated() {
		t.Fatalf("the state is still outdated:\n%s", readFile(t, path))
	}
	sess, ok := store.FindSession(name)
	if !ok {
		t.Fatalf("session %s is gone:\n%s", name, readFile(t, path))
	}
	return sess
}

func TestThePromptPathLeavesTheBindingOfALegacySessionToServe(t *testing.T) {
	path := legacyChannelSessionState(t)
	before := readFile(t, path)
	_, err := promptRegistryOverGateways(t, path, forumChatTerminal(forumUnconfigured))
	if err == nil || !strings.Contains(err.Error(), "herrscher serve --env-file") || !strings.Contains(err.Error(), "FORUM_TOKEN") {
		t.Fatalf("prompt path with forum unconfigured = %v, want the refusal sending to serve with the env file and naming FORUM_TOKEN", err)
	}
	assertStateUntouched(t, path, before)
}

func TestThePromptPathRefusalShowsWhyAGatewayDidNotBuild(t *testing.T) {
	path := legacyChannelSessionState(t)
	before := readFile(t, path)
	_, err := promptRegistryOverGateways(t, path, forumChatTerminal(forumFails))
	if err == nil || !strings.Contains(err.Error(), "forum: 401 unauthorized") {
		t.Fatalf("prompt path with forum failing = %v, want the refusal to carry the build failure", err)
	}
	assertStateUntouched(t, path, before)
}

func TestThePromptPathStillMigratesAStateWithNothingToBind(t *testing.T) {
	path := writeFormat0State(t, []map[string]any{{"name": "local", "cmd": "claude", "gateways": []string{kindTerminal}}}, nil)
	if _, err := promptRegistryOverGateways(t, path, forumChatTerminal(forumFails)); err != nil {
		t.Fatalf("prompt path with nothing to bind = %v, want it migrated", err)
	}
	boundSession(t, path, "local")
}

func TestServeBindsALegacySessionToTheChannelGatewaysItBuildsAndSaysHowToChangeThem(t *testing.T) {
	path := legacyChannelSessionState(t)
	out, err := serveMigrationOverGateways(t, path, forumChatTerminal(forumUnconfigured))
	if err != nil {
		t.Fatal(err)
	}
	if sess := boundSession(t, path, "triage"); !slices.Equal(sess.Gateways, []string{"chat"}) {
		t.Fatalf("triage after serve = %+v, want it bound to [chat]", sess)
	}
	if !strings.Contains(out, "bound to gateways chat; change with herrscher session gateways triage <kind>...") {
		t.Fatalf("serve announced:\n%s\nwant the binding and the command that changes it", out)
	}
}

func TestServeBindsALegacySessionToEveryConfiguredChannelGateway(t *testing.T) {
	path := legacyChannelSessionState(t)
	if _, err := serveMigrationOverGateways(t, path, forumChatTerminal(forumBuilds)); err != nil {
		t.Fatal(err)
	}
	if sess := boundSession(t, path, "triage"); !slices.Equal(sess.Gateways, []string{"forum", "chat"}) {
		t.Fatalf("triage after serve = %+v, want it bound to [forum chat]", sess)
	}
}

func TestServeRefusesToBindWhileAConfiguredGatewayIsDownAndNamesTheWaysOut(t *testing.T) {
	path := legacyChannelSessionState(t)
	before := readFile(t, path)
	_, err := serveMigrationOverGateways(t, path, forumChatTerminal(forumFails))
	if err == nil || !strings.Contains(err.Error(), "forum") || !strings.Contains(err.Error(), "or remove those settings if you no longer use that gateway") {
		t.Fatalf("serve with forum down = %v, want a refusal naming forum and the ways out", err)
	}
	assertStateUntouched(t, path, before)
}

func TestServeOnATerminalOnlyInstallKeepsALegacyChannelSessionDormant(t *testing.T) {
	path := legacyChannelSessionState(t)
	out, err := serveMigrationOverGateways(t, path, []contracts.Plugin{channelGatewayPlugin(kindTerminal, false)})
	if err != nil {
		t.Fatalf("serve on a terminal-only install = %v, want the session kept dormant", err)
	}
	if sess := boundSession(t, path, "triage"); len(sess.Gateways) != 0 || !sess.Dormant {
		t.Fatalf("triage after serve = %+v, want it dormant with no gateway", sess)
	}
	if !strings.Contains(out, "does not run") || !strings.Contains(out, "herrscher session gateways triage <kind>...") {
		t.Fatalf("serve announced:\n%s\nwant the dormant session and the command that binds it", out)
	}
}

func TestServeNamesTheCommandThatRebindsEachDormantSession(t *testing.T) {
	path := writeFormat0State(t, []map[string]any{
		{"name": "triage", "channelID": "1180000000000000201", "type": "thread", "cmd": "claude"},
		{"name": "ops", "channelID": "1180000000000000202", "type": "thread", "cmd": "claude"},
	}, nil)
	out, err := serveMigrationOverGateways(t, path, []contracts.Plugin{forumPlugin(forumUnconfigured), channelGatewayPlugin(kindTerminal, false)})
	if err != nil {
		t.Fatalf("serve with no channel gateway built = %v, want the sessions kept dormant", err)
	}
	for _, want := range []string{
		"bind it with herrscher session gateways triage forum (keep only",
		"bind it with herrscher session gateways ops forum (keep only",
		"these sessions are kept dormant and do not run until you bind them with the command named above: triage, ops",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("serve announced:\n%s\nwant %q", out, want)
		}
	}
}

func TestServeRefusalSaysWhyAConfiguredGatewayDidNotBuild(t *testing.T) {
	path := legacyChannelSessionState(t)
	_, err := serveMigrationOverGateways(t, path, forumChatTerminal(forumFails))
	if err == nil || !strings.Contains(err.Error(), "forum: 401 unauthorized") {
		t.Fatalf("serve with forum down = %v, want the refusal to carry why forum did not build", err)
	}
}

func TestADormantSessionCanBeClosed(t *testing.T) {
	path := legacyChannelSessionState(t)
	terminalOnly := []contracts.Plugin{channelGatewayPlugin(kindTerminal, false)}
	if _, err := serveMigrationOverGateways(t, path, terminalOnly); err != nil {
		t.Fatal(err)
	}
	reg, err := promptRegistryOverGateways(t, path, terminalOnly)
	if err != nil {
		t.Fatal(err)
	}
	if _, closeErr := reg.Dispatch(t.Context(), []string{"session", "close", "--name", "triage"}); closeErr != nil {
		t.Fatalf("closing a dormant session = %v, want it closed", closeErr)
	}
	store, err := state.ReadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if sess, open := store.FindSession("triage"); open {
		t.Fatalf("triage after session close = %+v, want it closed", sess)
	}
}

func TestADormantSessionIsBoundLaterWithSessionGateways(t *testing.T) {
	path := legacyChannelSessionState(t)
	if _, err := serveMigrationOverGateways(t, path, []contracts.Plugin{channelGatewayPlugin(kindTerminal, false)}); err != nil {
		t.Fatal(err)
	}
	reg, err := promptRegistryOverGateways(t, path, forumChatTerminal(forumUnconfigured))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Dispatch(t.Context(), []string{"session", "gateways", "triage", "forum", "chat"}); err != nil {
		t.Fatal(err)
	}
	if sess := boundSession(t, path, "triage"); !slices.Equal(sess.Gateways, []string{"forum", "chat"}) {
		t.Fatalf("triage after session gateways = %+v, want it bound to [forum chat]", sess)
	}
}

func TestSessionGatewaysWhileAnotherProcessHoldsTheStateLockSaysToRetry(t *testing.T) {
	path := writeFormat0State(t, nil, map[string]any{"format": 1, "instanceID": "inst", "sessions": []map[string]any{{"name": "triage", "channelID": "1180000000000000201", "type": "thread", "cmd": "claude", "gateways": []string{"chat"}}}})
	_, gws := builtHub(t, forumChatTerminal(forumBuilds)...)
	reg, err := NewRegistry(t.Context(), clitext.NewMessages(), NewMessages(), gws, Options{Runtime: testRuntime(t), StatePath: path, Instance: IDSetting{Value: "inst"}, Warnings: &bytes.Buffer{}})
	if err != nil {
		t.Fatal(err)
	}
	before := readFile(t, path)
	_, err = reg.Dispatch(t.Context(), []string{"session", "gateways", "triage", "forum"})
	if !errors.Is(err, ErrStateLockBusy) {
		t.Fatalf("session gateways with no daemon and no state lock = %v, want the state lock busy", err)
	}
	assertStateUntouched(t, path, before)
}

func TestSessionGatewaysIsForwardedToTheRunningDaemon(t *testing.T) {
	var ran, sent []string
	reg := operatorReg(t, &ran)
	if err := reg.Add(contracts.New("session", "gateways").Param("name", "session name", false).Do(func(context.Context, contracts.Input) (contracts.Result, error) {
		ran = append(ran, "gateways")
		return contracts.DataResult("local"), nil
	})); err != nil {
		t.Fatal(err)
	}
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(_ context.Context, _ string, argv []string) (string, bool, error) {
		sent = argv
		return "daemon bound it", true, nil
	}, false)
	out, err := cli.Plain(reg.Dispatch(t.Context(), []string{"session", "gateways", "triage", "forum", "chat"}))
	if err != nil || out != "daemon bound it" || len(ran) != 0 {
		t.Fatalf("session gateways with a daemon = %q, %v, ran locally %v, want the daemon to decide", out, err, ran)
	}
	if want := []string{"session", "gateways", "triage", "forum", "chat"}; !slices.Equal(sent, want) {
		t.Fatalf("forwarded argv = %v, want %v", sent, want)
	}
}

func TestServeDoesNotWaitForAFailedTerminalGatewayToBindAChannelSession(t *testing.T) {
	path := legacyChannelSessionState(t)
	plugins := []contracts.Plugin{channelGatewayPlugin("forum", false), channelGatewayPlugin("chat", false), channelGatewayPlugin(kindTerminal, true)}
	if _, err := serveMigrationOverGateways(t, path, plugins); err != nil {
		t.Fatalf("serve with only the terminal down = %v, want the channel session bound", err)
	}
	if sess := boundSession(t, path, "triage"); !slices.Equal(sess.Gateways, []string{"forum", "chat"}) {
		t.Fatalf("triage after serve = %+v, want it bound to [forum chat]", sess)
	}
}
