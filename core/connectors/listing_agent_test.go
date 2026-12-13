package connectors

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

func tokenFlagsService(t *testing.T) Service {
	t.Helper()
	provider := newFakeOAuthProvider(t)
	_, service, store := oauthService(t, provider)
	service = service.WithTokenStore(unreadableSlot{memoryTokens: store, slot: service.tokenSlot("broken")})
	agents := map[string]Access{"agent-a": AccessRead}
	for _, name := range []string{"gated", "broken", "fine"} {
		instance := oauthInstance(name)
		instance.Agents = agents
		if err := service.Catalog().Add(t.Context(), instance, nil, ""); err != nil {
			t.Fatalf("Add(%s): %v", name, err)
		}
	}
	if err := store.Save(t.Context(), service.tokenSlot("gated"), oauthflow.Tokens{AccessToken: "old", RefreshToken: oauthRefresh, Expiry: time.Now().Add(time.Hour), NeedsSignIn: true}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Save(t.Context(), service.tokenSlot("fine"), oauthflow.Tokens{AccessToken: "live", RefreshToken: oauthRefresh, Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	return service
}

func TestAnAgentListingCarriesTheTokenFlags(t *testing.T) {
	service := tokenFlagsService(t)

	listed, err := service.Visible(t.Context(), Caller{Agent: "agent-a"})
	if err != nil {
		t.Fatalf("Visible for an agent: %v", err)
	}
	seen := make(map[string]Listing)
	for _, listing := range listed {
		seen[listing.Name] = listing
	}
	if len(seen) != 3 {
		t.Fatalf("Visible = %+v, want the three instances the agent reads", listed)
	}
	if !seen["gated"].NeedsReconnect || seen["gated"].TokensUnreadable || seen["gated"].Default != AccessRead {
		t.Fatalf("gated = %+v, want to reconnect with its own read access", seen["gated"])
	}
	if !seen["broken"].TokensUnreadable || seen["broken"].NeedsReconnect {
		t.Fatalf("broken = %+v, want unreadable and not to reconnect", seen["broken"])
	}
	if seen["fine"].NeedsReconnect || seen["fine"].TokensUnreadable {
		t.Fatalf("fine = %+v, want no flag", seen["fine"])
	}
}

func TestAnAgentWithoutAccessNeverSeesAnInstance(t *testing.T) {
	service := tokenFlagsService(t)
	hidden := Instance{Name: "hidden", Kind: connectorstest.KindLinked, Folders: []string{"Confidentiel"}, Default: AccessNone}
	if err := service.Catalog().Add(t.Context(), hidden, nil, ""); err != nil {
		t.Fatalf("Add(hidden): %v", err)
	}

	operator, err := service.Visible(t.Context(), Operator())
	if err != nil {
		t.Fatalf("Visible for the operator: %v", err)
	}
	if !slices.ContainsFunc(operator, namedHidden) {
		t.Fatalf("operator Visible = %+v, want the hidden instance", operator)
	}

	listed, err := service.Visible(t.Context(), Caller{Agent: "agent-a"})
	if err != nil {
		t.Fatalf("Visible for an agent: %v", err)
	}
	if slices.ContainsFunc(listed, namedHidden) {
		t.Fatalf("agent Visible = %+v, want no hidden instance", listed)
	}
	got, err := json.Marshal(listed)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	for _, leaked := range []string{"hidden", "linked", "Confidentiel"} {
		if strings.Contains(string(got), leaked) {
			t.Fatalf("agent listing JSON = %s, leaks %q", got, leaked)
		}
	}
}

func TestTheListingJSONNamesTheTokenFlags(t *testing.T) {
	service := tokenFlagsService(t)

	cases := []struct {
		name   string
		caller Caller
		want   string
	}{
		{
			name:   "operator",
			caller: Operator(),
			want:   `[{"name":"gated","kind":"oauth","default":"none","agents":{"agent-a":"read"},"needs_reconnect":true},{"name":"broken","kind":"oauth","default":"none","agents":{"agent-a":"read"},"tokens_unreadable":true},{"name":"fine","kind":"oauth","default":"none","agents":{"agent-a":"read"}}]`,
		},
		{
			name:   "agent",
			caller: Caller{Agent: "agent-a"},
			want:   `[{"name":"gated","kind":"oauth","default":"read","needs_reconnect":true},{"name":"broken","kind":"oauth","default":"read","tokens_unreadable":true},{"name":"fine","kind":"oauth","default":"read"}]`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			listed, err := service.Visible(t.Context(), tc.caller)
			if err != nil {
				t.Fatalf("Visible: %v", err)
			}
			got, err := json.Marshal(listed)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			if string(got) != tc.want {
				t.Fatalf("listing JSON =\n%s\nwant\n%s", got, tc.want)
			}
		})
	}
}

func namedHidden(listing Listing) bool { return listing.Name == "hidden" }
