package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestAuthModeOfTheDefaultFollowsTheTokenVariable(t *testing.T) {
	withToken := envGetter(map[string]string{backendfixture.TokenEnv: "present"})
	if got := authModeOf(backendfixture.Kind, withToken); got != usage.AuthKey {
		t.Fatalf("authModeOf with the token variable set = %v, want key", got)
	}
	withoutToken := envGetter(map[string]string{backendfixture.TokenEnv: ""})
	if got := authModeOf(backendfixture.Kind, withoutToken); got != usage.AuthSubscription {
		t.Fatalf("authModeOf with the token variable empty = %v, want subscription", got)
	}
}

func TestAuthModeOfAKindWithoutTokenIsSubscription(t *testing.T) {
	getenv := envGetter(map[string]string{backendfixture.TokenEnv: "present"})
	if got := authModeOf("undeclared-kind", getenv); got != usage.AuthSubscription {
		t.Fatalf("authModeOf for a kind without token declaration = %v, want subscription", got)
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
