package host

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type placeGateway struct {
	fakeGateway

	kind string
}

func (g placeGateway) Manifest() contracts.Manifest { return contracts.Manifest{Kind: g.kind} }

func placedFamily(t *testing.T, kinds ...string) gatewayFamily {
	t.Helper()
	family := gatewayFamilyFor(t, nil)
	var installed []plugin.Plugin
	for _, kind := range kinds {
		family.sessions.gateways = append(family.sessions.gateways, Deps{Gateway: placeGateway{kind: kind}})
		installed = append(installed, plugin.Plugin{Manifest: contracts.Manifest{Kind: kind}})
	}
	dir := t.TempDir()
	family.plugins = settings.NewPlugins(func() []plugin.Plugin { return installed }, settings.NewVariables(settings.Places{Vault: func() string { return dir }}))
	return family
}

func operatorContext() context.Context {
	return authz.WithPrincipal(context.Background(), authz.Principal{ID: authz.LocalPrincipal})
}

func outsiderContext() context.Context {
	return authz.WithPrincipal(context.Background(), authz.Principal{ID: "outsider"})
}

func listingOf(ctx context.Context, t *testing.T, family gatewayFamily) gatewayListing {
	t.Helper()
	listing, err := family.listing(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return listing
}

func rowNamed(t *testing.T, listing gatewayListing, kind string) gatewayRow {
	t.Helper()
	for _, row := range listing.Gateways {
		if row.Name == kind {
			return row
		}
	}
	t.Fatalf("no row for %s in %+v", kind, listing.Gateways)
	return gatewayRow{}
}

func TestAnAdoptedSalonLinksThePlace(t *testing.T) {
	family := placedFamily(t, "chat")
	must(t, family.store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Project: "alpha", Salons: map[string]string{"chat": "C1"}, AdoptedSalons: []string{"chat"}}, nil))

	if !family.linked(noticeroute.Place{Surface: "chat", Project: "alpha"}) {
		t.Fatal("a salon adopted from an existing channel does not link its place")
	}
}

func TestTheListShowsEachProjectWithItsCutStreams(t *testing.T) {
	family := placedFamily(t, "chat")
	must(t, family.store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Project: "alpha", Salons: map[string]string{"chat": "C1"}}, nil))
	must(t, family.store.ChangePlaceRoutes(func(current noticeroute.Policy) noticeroute.Policy {
		return current.WithPlace(noticeroute.Place{Surface: "chat", Project: "alpha"}, []noticeroute.PlaceSetting{{Stream: noticeroute.StreamMessages, Receives: false}})
	}))

	row := rowNamed(t, listingOf(operatorContext(), t, family), "chat")

	want := []gatewayPlace{{Project: "alpha", Messages: false, Approvals: true, Turns: true}}
	if len(row.Places) != 1 || row.Places[0] != want[0] {
		t.Fatalf("places = %+v, want %+v", row.Places, want)
	}
}

func TestAProjectOutsiderCannotSeeAPrivateProjectsPlaces(t *testing.T) {
	family := placedFamily(t, "chat")
	must(t, family.store.AddProject(projects.Project{Name: "secret", Visibility: projects.VisibilityPrivate}))
	must(t, family.store.AddProjectMember("secret", authz.LocalPersonID, projects.RoleAdmin, authz.Actor{Person: authz.LocalPersonID}, time.Now()))
	must(t, family.store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Project: "secret", Salons: map[string]string{"chat": "C1"}}, nil))

	row := rowNamed(t, listingOf(outsiderContext(), t, family), "chat")

	if len(row.Places) != 0 {
		t.Fatalf("an outsider sees the places of a private project: %+v", row.Places)
	}
}

func TestTheTokenHintKeepsTheStartOfALongTokenOnly(t *testing.T) {
	if got := tokenHint("abcdefghijklmnop"); got != "abcd…" {
		t.Fatalf("hint = %q, want the first four characters", got)
	}
	if got := tokenHint("short"); got != "…" {
		t.Fatalf("hint = %q, want a bare mask for a short token", got)
	}
}

func TestTheListJSONCarriesPlacesAndNoTokenForAViewer(t *testing.T) {
	family := placedFamily(t, "chat")
	must(t, family.store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Project: "alpha", Salons: map[string]string{"chat": "C1"}}, nil))

	data, err := json.Marshal(listingOf(outsiderContext(), t, family))
	must(t, err)

	if !strings.Contains(string(data), `"places":[{"project":"alpha","messages":true,"approvals":true,"turns":true}]`) {
		t.Fatalf("list JSON %s lacks the places of the project", data)
	}
	if strings.Contains(string(data), `"token"`) {
		t.Fatalf("list JSON %s shows a token to a viewer", data)
	}
}

func TestAnUnreadableVaultLeavesTheTokenOutOfTheList(t *testing.T) {
	family := placedFamily(t, "chat")
	blocked := filepath.Join(t.TempDir(), "vault")
	must(t, os.WriteFile(blocked, []byte("not a directory"), 0o600))
	installed := []plugin.Plugin{{Manifest: contracts.Manifest{Kind: "chat", Config: []contracts.Setting{{Key: "token", Env: "CHAT_TOKEN", Kind: contracts.SettingSecret}}}}}
	family.plugins = settings.NewPlugins(func() []plugin.Plugin { return installed }, settings.NewVariables(settings.Places{Vault: func() string { return blocked }}))
	if _, _, err := family.plugins.Token(t.Context(), "chat"); err == nil {
		t.Fatal("the vault was read, the test proves nothing")
	}

	if row := rowNamed(t, listingOf(operatorContext(), t, family), "chat"); row.Token != nil {
		t.Fatalf("token = %+v, want none when the vault cannot be read", row.Token)
	}
}
