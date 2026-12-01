//go:build unix

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/host"
)

const legacyTriageState = `{"home": {"id": "h", "type": "category"}, "sessions": [{"name": "triage", "channelID": "1180000000000000201", "type": "thread", "cmd": "claude"}]}`

type channelOnly struct{ talker }

func wiringPlugin(kind string, buildErr error) contracts.Plugin {
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryGateway},
		Gateway: func(context.Context, contracts.PluginConfig) (contracts.GatewaySet, error) {
			if buildErr != nil {
				return contracts.GatewaySet{}, buildErr
			}
			return contracts.GatewaySet{Gateway: channelOnly{}}, nil
		},
	}
}

func stateBytes(t *testing.T, dir string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func assertStateBytes(t *testing.T, dir string, before []byte) {
	t.Helper()
	if after := stateBytes(t, dir); !bytes.Equal(after, before) {
		t.Fatalf("a refused migration touched the state:\n%s", after)
	}
}

func TestServeWiresTheGatewaysStillPendingIntoTheMigration(t *testing.T) {
	dir := stateDirHolding(t, legacyTriageState)
	before := stateBytes(t, dir)
	hub, err := host.BuildHub(t.Context(), []contracts.Plugin{wiringPlugin("forum", errors.New("401 unauthorized")), wiringPlugin("chat", nil)}, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(reexecMarker, reexecBridge)
	started, err := startedFrom(testMessages(), hub, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	opts := started.hubOptions(host.Options{
		StatePath:  filepath.Join(dir, "state.json"),
		Runtime:    testRuntime(t),
		Instance:   host.IDSetting{Value: "work"},
		Warnings:   &strings.Builder{},
		ConfigPath: filepath.Join(dir, "config.json"),
	})
	if !slices.Equal(opts.GatewayKinds, registeredGatewayKinds()) {
		t.Fatalf("serve wires gateway kinds %v, want every registered kind %v", opts.GatewayKinds, registeredGatewayKinds())
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err = host.RunHub(ctx, testMessages(), host.NewMessages(), started.gws, nil, opts)
	if err == nil || !strings.Contains(err.Error(), "these configured gateways did not build: forum") || !strings.Contains(err.Error(), "forum: 401 unauthorized") {
		t.Fatalf("serve with forum still down = %v, want the migration to refuse naming forum and why it did not build", err)
	}
	assertStateBytes(t, dir, before)
}

func TestThePromptRegistryChecksTheConfiguredCompactionStackBeforeMigrating(t *testing.T) {
	dir := format0StateDir(t)
	before := stateBytes(t, dir)
	_, err := newPromptRegistry(t.Context(), testRuntime(t), testMessages(), host.NewMessages(), config.Config{Instance: "work", CompactStack: []string{"nosuchstage"}}, i18n.English)
	if err == nil || !strings.Contains(err.Error(), "nosuchstage") {
		t.Fatalf("prompt registry with an unknown compaction stage = %v, want the refusal naming it", err)
	}
	assertStateBytes(t, dir, before)
}

func TestThePromptRegistryRefusalNamesTheGatewaysThisProcessDidNotBuild(t *testing.T) {
	dir := stateDirHolding(t, legacyTriageState)
	before := stateBytes(t, dir)
	_, err := newPromptRegistry(t.Context(), testRuntime(t), testMessages(), host.NewMessages(), config.Config{Instance: "work"}, i18n.English)
	if err == nil || !strings.Contains(err.Error(), "herrscher serve --env-file") || !strings.Contains(err.Error(), "discord:") {
		t.Fatalf("prompt registry on a legacy session to bind = %v, want the refusal sending to serve and naming the unconfigured discord gateway", err)
	}
	assertStateBytes(t, dir, before)
}
