package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestTheAPIKeyFollowsTheTokenVariable(t *testing.T) {
	present := envGetter(map[string]string{backendfixture.TokenEnv: "present"})
	empty := envGetter(map[string]string{backendfixture.TokenEnv: ""})
	if !apiKeySet(backendfixture.Kind, present) {
		t.Error("the token variable set: want an API key")
	}
	if apiKeySet(backendfixture.Kind, empty) {
		t.Error("the token variable empty: want no API key")
	}
	if apiKeySet("undeclared-kind", present) {
		t.Error("a kind without token declaration: want no API key")
	}
}

func TestLimitTargetCarriesTheAuthModeWithoutCredential(t *testing.T) {
	target := limitTarget(testBackendPlugin(backendfixture.Kind), "", false, envGetter(map[string]string{backendfixture.TokenEnv: "sk-secret"}), nil)
	if target.Auth != usage.AuthKey {
		t.Fatalf("limitTarget Auth = %v, want key", target.Auth)
	}
	if target.Credential != "" {
		t.Fatalf("limitTarget Credential = %q, want no credential carried", target.Credential)
	}
}
