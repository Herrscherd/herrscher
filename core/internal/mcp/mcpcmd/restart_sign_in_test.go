package mcpcmd_test

import (
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
)

const bubbleBase = "https://nettle.provider.test"

func restartAgainst(t *testing.T, handler http.Handler, probed *[]string) (*desk, error) {
	t.Helper()
	client := &http.Client{Transport: inProcess{handler: handler}, Timeout: requestTimeout}
	desk := deskOf(t, setup{probe: recordingAuthorization(probed), keeper: keeperHolding(t, client, freshTokens())}, signedInServer(bubbleBase))
	_, err := desk.run(t, "restart", args{"name": nettle})
	return desk, err
}

func TestMCPRestartSaysTheSignInExpiredWhenEvenARenewedTokenIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		handler, renewals := acceptingOnly(t, "AT-someone-else")
		var probed []string
		desk, err := restartAgainst(t, handler, &probed)
		if err == nil {
			t.Fatal("restart succeeded against a server that refuses the renewed token")
		}
		if cause := desk.stored(t, nettle).Cause; cause != mcpregistry.CauseOAuthExpired {
			t.Fatalf("cause after the refusal = %q, want %q", cause, mcpregistry.CauseOAuthExpired)
		}
		if got := renewals.Load(); got != 1 {
			t.Fatalf("%d token renewals, want exactly one", got)
		}
	})
}

func TestMCPRestartRenewsARefusedTokenOnceAndProbesWithTheRenewedOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		handler, renewals := acceptingOnly(t, "AT-renewed")
		var probed []string
		desk, err := restartAgainst(t, handler, &probed)
		if err != nil {
			t.Fatalf("restart after a renewal the server accepts: %v", err)
		}
		if len(probed) != 1 || probed[0] != "Bearer AT-renewed" {
			t.Fatalf("probes = %q, want one probe with the renewed token", probed)
		}
		if got := renewals.Load(); got != 1 {
			t.Fatalf("%d token renewals, want one", got)
		}
		if status := desk.stored(t, nettle).Status; status != mcp.StatusConnected {
			t.Fatalf("status after the accepted restart = %q, want connected", status)
		}
	})
}
