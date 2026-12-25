package host

import (
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/control"
)

func TestEveryBridgeEnvKeyIsAllowedOrRemovedForRemoteRuns(t *testing.T) {
	resetGatewayCapture(t)
	captureGatewayCreds(func(k string) string {
		return map[string]string{EnvGatewayURL: "https://gateway.example", EnvGatewayToken: "gw-token"}[k]
	}, func(string) error { return nil })
	t.Setenv(envAnnounceKey, "announce-value")

	specs := []contracts.Spec{{Path: []string{"session", "list"}}}
	produced := hubBridgeEnv(specs, operatorRegistryForTest(t).Index().Verb, 128, "core", true, true)
	produced = append(produced, GatewayEnvPairs()...)
	produced = append(produced, AnnounceKeyEnvPairs()...)
	if len(GatewayEnvPairs()) == 0 || len(AnnounceKeyEnvPairs()) == 0 {
		t.Fatal("the fixture must produce the gateway and announce pairs")
	}

	removed := []string{control.GatewayURLVar, control.GatewayAuthVar, control.AnnounceKeyVar}
	for _, kv := range produced {
		key, _, _ := strings.Cut(kv, "=")
		if !slices.Contains(remoteBridgeEnvNames(), key) && !slices.Contains(removed, key) {
			t.Fatalf("%s is produced for the bridge but is neither allowed nor removed for remote runs", key)
		}
	}
}

func TestDaemonCredentialsAreNeverAllowedForRemoteRuns(t *testing.T) {
	for _, secret := range []string{control.GatewayURLVar, control.GatewayAuthVar, control.AnnounceKeyVar, envx.SessionTokenVar} {
		if slices.Contains(remoteBridgeEnvNames(), secret) {
			t.Fatalf("%s is allowed on a remote host", secret)
		}
	}
}

func TestRemoteRunsKeepTheVariablesTheBridgeNeedsThere(t *testing.T) {
	for _, needed := range []string{EnvCapabilities, EnvSelfToolsBytes, EnvSelfToolsExpose, EnvContextDelta, EnvStablePrefix} {
		if !slices.Contains(remoteBridgeEnvNames(), needed) {
			t.Fatalf("%s is dropped for remote runs, the far bridge cannot work without it", needed)
		}
	}
}
