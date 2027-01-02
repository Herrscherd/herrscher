package host

import (
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/agenttools"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/startupsecret"
)

func TestEveryBridgeEnvKeyIsAllowedOrRemovedForRemoteRuns(t *testing.T) {
	t.Setenv(startupsecret.GatewayURLVar, "https://gateway.example")
	t.Setenv(startupsecret.GatewayTokenVar, "gw-token")
	t.Setenv(startupsecret.AnnounceKeyVar, "announce-value")

	specs := []command.Spec{{Path: []string{"session", "list"}}}
	produced := slices.Concat(hubBridgeEnv(specs, operatorRegistryForTest(t).Index().Verb, true, true), selfToolsBridgeEnv(128, "core"))
	gateway, announce := startupsecret.Gateway.EnvPairs(), startupsecret.AnnounceKey.EnvPairs()
	produced = append(produced, gateway...)
	produced = append(produced, announce...)
	if len(gateway) == 0 || len(announce) == 0 {
		t.Fatal("the fixture must produce the gateway and announce pairs")
	}

	removed := []string{startupsecret.GatewayURLVar, startupsecret.GatewayTokenVar, startupsecret.AnnounceKeyVar}
	for _, kv := range produced {
		key, _, _ := strings.Cut(kv, "=")
		if !slices.Contains(remoteBridgeEnvNames(), key) && !slices.Contains(removed, key) {
			t.Fatalf("%s is produced for the bridge but is neither allowed nor removed for remote runs", key)
		}
	}
}

func TestDaemonCredentialsAreNeverAllowedForRemoteRuns(t *testing.T) {
	for _, secret := range []string{startupsecret.GatewayURLVar, startupsecret.GatewayTokenVar, startupsecret.AnnounceKeyVar, envx.SessionTokenVar} {
		if slices.Contains(remoteBridgeEnvNames(), secret) {
			t.Fatalf("%s is allowed on a remote host", secret)
		}
	}
}

func TestRemoteRunsKeepTheVariablesTheBridgeNeedsThere(t *testing.T) {
	for _, needed := range []string{agentlaunch.EnvCapabilities, agenttools.EnvSelfToolsBytes, agenttools.EnvSelfToolsExpose, agentlaunch.EnvContextDelta, agentlaunch.EnvStablePrefix} {
		if !slices.Contains(remoteBridgeEnvNames(), needed) {
			t.Fatalf("%s is dropped for remote runs, the far bridge cannot work without it", needed)
		}
	}
}
