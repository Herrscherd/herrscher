package mcpcmd_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpauth"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	ownerSession = "owner-session"
	otherSession = "other-session"
	stallBudget  = 3500 * time.Millisecond
)

func signedInDesk(t *testing.T, handler http.Handler, tokens oauthflow.Tokens, strangers bool) *desk {
	t.Helper()
	provider := servedBy(t, handler)
	server := signedInServer(provider.URL)
	server.Owner = authz.LocalPersonID
	desk := deskOf(t, setup{keeper: keeperHolding(t, clientOf(provider), tokens), strangers: strangers}, server)
	if err := desk.store.AddPerson(organisation.Person{ID: otherPerson}); err != nil {
		t.Fatal(err)
	}
	sessions := []state.Session{
		{Name: ownerSession, ChannelID: "c-owner", Vendor: backendfixture.Kind, Person: authz.LocalPersonID},
		{Name: otherSession, ChannelID: "c-other", Vendor: backendfixture.Kind, Person: otherPerson},
	}
	for idx := range sessions {
		if err := desk.store.AddSessionInSlot(sessions[idx], nil); err != nil {
			t.Fatal(err)
		}
	}
	return desk
}

func (d *desk) authorization(t *testing.T, given args) (string, error) {
	t.Helper()
	given["name"] = nettle
	out, err := d.runJSON(t, "header", given)
	if err != nil {
		return "", err
	}
	var headers map[string]string
	if err := json.Unmarshal([]byte(out), &headers); err != nil {
		t.Fatalf("header reply %q is not JSON: %v", out, err)
	}
	return headers["Authorization"], nil
}

func requireRefusal(t *testing.T, err error, want mcpregistry.Refusal) {
	t.Helper()
	refused, ok := errors.AsType[*mcpregistry.RefusedError](err)
	if !ok || refused.Refusal != want {
		t.Fatalf("error = %v, want the refusal %q", err, want)
	}
}

func TestMCPHeaderServesTheOwnerSessionAfterTheRenewalItNeeds(t *testing.T) {
	cases := []struct {
		name     string
		accepted string
		tokens   oauthflow.Tokens
		given    args
		renewals int32
	}{
		{name: "fresh token", accepted: "AT-owner", tokens: freshTokens(), given: args{"session": ownerSession}},
		{name: "expired token", accepted: "AT-renewed", tokens: expiredTokens(), given: args{"session": ownerSession}, renewals: 1},
		{name: "renewal asked", accepted: "AT-renewed", tokens: freshTokens(), given: args{"session": ownerSession, "renew": "true"}, renewals: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler, renewals := acceptingOnly(t, tc.accepted)
			got, err := signedInDesk(t, handler, tc.tokens, false).authorization(t, tc.given)
			if err != nil || got != "Bearer "+tc.accepted {
				t.Fatalf("header = %q, %v, want the bearer %s", got, err, tc.accepted)
			}
			if renewals.Load() != tc.renewals {
				t.Fatalf("%d token renewals, want %d", renewals.Load(), tc.renewals)
			}
		})
	}
}

func TestMCPHeaderRefusesACallerWithoutTheSessionToken(t *testing.T) {
	handler, _ := acceptingOnly(t, "AT-owner")
	_, err := signedInDesk(t, handler, freshTokens(), true).authorization(t, args{"session": ownerSession})
	requireRefusal(t, err, mcpregistry.RefusedCaller)
}

func TestMCPHeaderRefusesTheSessionOfAnotherPerson(t *testing.T) {
	handler, _ := acceptingOnly(t, "AT-owner")
	_, err := signedInDesk(t, handler, freshTokens(), false).authorization(t, args{"session": otherSession})
	requireRefusal(t, err, mcpregistry.RefusedHeaders)
}

func TestMCPHeaderAnswersWithinItsBudgetWhenTheProviderStalls(t *testing.T) {
	release := make(chan struct{})
	desk := signedInDesk(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }), expiredTokens(), false)
	t.Cleanup(func() { close(release) })
	started := time.Now()
	_, err := desk.authorization(t, args{"session": ownerSession})
	if elapsed := time.Since(started); elapsed > stallBudget {
		t.Fatalf("header took %v against a stalled provider, want at most %v", elapsed, stallBudget)
	}
	requireRefusal(t, err, mcpregistry.RefusedHeadersProvider)
}

func TestMCPHeaderNeverSendsTheTokenToAPlainHTTPServer(t *testing.T) {
	handler, renewals := acceptingOnly(t, "AT-owner")
	desk := signedInDesk(t, handler, freshTokens(), false)
	if _, err := desk.store.UpdateMCPServer(nettle, func(server *mcp.Record) {
		server.URL = overPlainHTTP(strings.TrimSuffix(server.URL, "/mcp"))
	}); err != nil {
		t.Fatal(err)
	}
	got, err := desk.authorization(t, args{"session": ownerSession})
	if !errors.Is(err, mcpauth.ErrInsecureServer) || got != "" {
		t.Fatalf("header = %q, %v, want ErrInsecureServer and no header", got, err)
	}
	if renewals.Load() != 0 {
		t.Fatalf("%d token requests for a plain HTTP server, want none", renewals.Load())
	}
	refusal, ok := errors.AsType[*clitext.RefusalError](err)
	if !ok {
		t.Fatalf("header = %v, want a refusal its reader can translate", err)
	}
	if text := refusal.Phrase(clitext.NewMessages(), i18n.French); !strings.Contains(text, "en HTTP simple") || !strings.Contains(text, nettle) {
		t.Fatalf("french refusal = %q, want it to name %s and plain HTTP in French", text, nettle)
	}
}

func TestMCPHeaderMarksTheServerWhenItsTokenIsRefused(t *testing.T) {
	for name, tokens := range map[string]oauthflow.Tokens{"fresh": freshTokens(), "expired": expiredTokens()} {
		t.Run(name, func(t *testing.T) {
			handler, renewals := acceptingOnly(t, "AT-nobody")
			desk := signedInDesk(t, handler, tokens, false)
			_, err := desk.authorization(t, args{"session": ownerSession})
			requireRefusal(t, err, mcpregistry.RefusedHeaders)
			if renewals.Load() != 1 {
				t.Fatalf("%d token renewals for a refused token, want exactly one", renewals.Load())
			}
			if cause := desk.storedNettle(t).Cause; cause != mcpregistry.CauseOAuthExpired {
				t.Fatalf("cause after a refused token = %q, want %q", cause, mcpregistry.CauseOAuthExpired)
			}
		})
	}
}
