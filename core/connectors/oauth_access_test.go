package connectors

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

func secretsWithTokens(t *testing.T, provider *fakeOAuthProvider, tokens *oauthflow.Tokens) contracts.ConnectorSecrets {
	t.Helper()
	_, service, store := oauthService(t, provider)
	if tokens != nil {
		if err := store.Save(t.Context(), service.tokenSlot(testInstance), *tokens); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}
	secrets, err := service.secretsFor(oauthInstance(testInstance))
	if err != nil {
		t.Fatalf("secretsFor: %v", err)
	}
	return secrets
}

func staleTokens() *oauthflow.Tokens {
	return &oauthflow.Tokens{AccessToken: "stale", RefreshToken: oauthRefresh, Expiry: time.Now().Add(-time.Hour)}
}

func secretsWaitingForASignIn(t *testing.T) map[string]contracts.ConnectorSecrets {
	t.Helper()
	refusing := newFakeOAuthProvider(t)
	refusing.refuseRefresh = true
	unnamed := newFakeOAuthProvider(t)
	unnamed.refuseUnnamed = true
	marked := staleTokens()
	marked.NeedsSignIn = true
	return map[string]contracts.ConnectorSecrets{
		"the provider refuses the refresh":     secretsWithTokens(t, refusing, staleTokens()),
		"the provider refuses without a name":  secretsWithTokens(t, unnamed, staleTokens()),
		"an earlier refusal marked the tokens": secretsWithTokens(t, newFakeOAuthProvider(t), marked),
		"the host holds no token":              secretsWithTokens(t, newFakeOAuthProvider(t), nil),
	}
}

func TestAConnectorIsToldItsAccessTokenIsMissingWhenOnlyASignInRepairsIt(t *testing.T) {
	for name, secrets := range secretsWaitingForASignIn(t) {
		t.Run(name, func(t *testing.T) {
			if _, err := secrets.Secret(t.Context(), contracts.ConnectorAccessToken); !errors.Is(err, contracts.ErrConnectorSecretMissing) {
				t.Fatalf("Secret err = %v, want ErrConnectorSecretMissing", err)
			}
		})
	}
}

func TestAMissingAccessTokenReadsOnlyAsItsTranslatedCause(t *testing.T) {
	messages := clitext.NewMessages()
	for name, secrets := range secretsWaitingForASignIn(t) {
		t.Run(name, func(t *testing.T) {
			_, err := secrets.Secret(t.Context(), contracts.ConnectorAccessToken)
			for _, lang := range []i18n.Language{i18n.French, i18n.English} {
				text, translated := messages.ErrorText(lang, err)
				if !translated || strings.Contains(text, contracts.ErrConnectorSecretMissing.Error()) {
					t.Errorf("ErrorText(%s) = %q, translated %v, want the translated cause alone", lang, text, translated)
				}
			}
		})
	}
}

func TestAProviderOutageIsNotAMissingAccessToken(t *testing.T) {
	unreachable := newFakeOAuthProvider(t)
	unreachable.server.Close()
	overloaded := newFakeOAuthProvider(t)
	overloaded.server.Config.Handler = http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusServiceUnavailable)
	})
	for name, provider := range map[string]*fakeOAuthProvider{"unreachable": unreachable, "overloaded": overloaded} {
		t.Run(name, func(t *testing.T) {
			_, err := secretsWithTokens(t, provider, staleTokens()).Secret(t.Context(), contracts.ConnectorAccessToken)
			if err == nil || errors.Is(err, contracts.ErrConnectorSecretMissing) {
				t.Fatalf("Secret err = %v, want the outage without ErrConnectorSecretMissing", err)
			}
		})
	}
}
