package host

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func familyMissingRelay(t *testing.T) gatewayFamily {
	t.Helper()
	family := gatewayFamilyFor(t, nil)
	family.missing = []InstallableGateway{{Name: "relay", Module: "example.test/acme/relay", DisplayName: "Relay"}}
	return family
}

func TestTheOperatorSeesTheGatewaysLeftToInstall(t *testing.T) {
	listing := listingOf(operatorContext(), t, familyMissingRelay(t))
	encoded, err := json.Marshal(listing)
	if err != nil {
		t.Fatal(err)
	}
	want := `"installable":[{"name":"relay","module":"example.test/acme/relay","displayName":"Relay"}]`
	if !strings.Contains(string(encoded), want) {
		t.Fatalf("listing = %s, want %s", encoded, want)
	}
	text, err := listing.RenderText(clitext.NewMessages(), i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "herrscher plugin add example.test/acme/relay") {
		t.Fatalf("text = %q, want the command that adds relay", text)
	}
}

func TestTheGatewaysLeftToInstallAreForTheOperatorAlone(t *testing.T) {
	listing := listingOf(t.Context(), t, familyMissingRelay(t))
	if len(listing.Installable) != 0 {
		t.Fatalf("installable = %+v for a reader who is not the operator, want none", listing.Installable)
	}
}

func TestTheInstallableFieldIsLeftOutWhenTheHostHoldsEveryGateway(t *testing.T) {
	encoded, err := json.Marshal(listingOf(operatorContext(), t, gatewayFamilyFor(t, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "installable") {
		t.Fatalf("listing = %s, want no installable field", encoded)
	}
}
