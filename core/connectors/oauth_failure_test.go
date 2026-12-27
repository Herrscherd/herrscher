package connectors_test

import (
	"fmt"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

func TestEveryOAuthSignInFailureHasItsOwnCatalogKey(t *testing.T) {
	cases := []struct {
		sentinel error
		key      clitext.Key
	}{
		{oauthflow.ErrReconnect, clitext.HostFaultOAuthReconnect},
		{oauthflow.ErrNoTokens, clitext.HostFaultOAuthNoTokens},
		{oauthflow.ErrFlowLate, clitext.HostFaultOAuthLate},
		{oauthflow.ErrProviderRefused, clitext.HostFaultOAuthRefused},
		{oauthflow.ErrProviderUnavailable, clitext.HostFaultOAuthUnavailable},
		{oauthflow.ErrLoopbackBusy, clitext.HostFaultOAuthLoopback},
		{oauthflow.ErrFlowBusy, clitext.HostFaultOAuthBusy},
		{connectors.ErrSignInNameBusy, clitext.HostFaultOAuthNameBusy},
		{connectors.ErrClientIDMissing, clitext.HostFaultOAuthClientID},
		{oauthflow.ErrTokensBusy, clitext.HostFaultOAuthTokensBusy},
		{connectors.ErrRemoveAgain, clitext.HostFaultRemoveAgain},
	}
	seen := make(map[clitext.Key]bool)
	for _, tc := range cases {
		key, known := connectors.SignInFailureKey(fmt.Errorf("wrapped: %w", tc.sentinel))
		if !known || key != tc.key {
			t.Fatalf("connectors.SignInFailureKey(%v) = %q, %v, want %q", tc.sentinel, key, known, tc.key)
		}
		if seen[key] {
			t.Fatalf("key %q is shared by two sentinels", key)
		}
		seen[key] = true
	}
	if _, known := connectors.SignInFailureKey(connectors.ErrNotOAuthKind); known {
		t.Fatal("an error that is not a browser sign in failure got a key")
	}
}
