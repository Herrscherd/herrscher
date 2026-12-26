package vaultcmd

import (
	"encoding/json"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/vault"
)

func runVaultListJSON(t *testing.T) []byte {
	t.Helper()
	result, err := vaultRegistry(t, "").Run(t.Context(), []string{FamilyName, "list"}, contracts.Input{})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(result.Data())
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func decodeListing(t *testing.T, raw []byte) (key map[string]any, entries []map[string]any) {
	t.Helper()
	var listing struct {
		Key     map[string]any   `json:"key"`
		Entries []map[string]any `json:"entries"`
	}
	if err := json.Unmarshal(raw, &listing); err != nil {
		t.Fatalf("list --json %s: %v", raw, err)
	}
	return listing.Key, listing.Entries
}

func TestVaultListJSONNamesEachEntryWithoutItsValue(t *testing.T) {
	useVaultState(t)
	if _, err := runVaultVerb(t, verbSentinel, verbSet, map[string]string{paramName: "arbor-main"}); err != nil {
		t.Fatal(err)
	}
	raw := runVaultListJSON(t)
	if strings.Contains(string(raw), verbSentinel) {
		t.Fatalf("list --json leaks the secret value: %s", raw)
	}
	_, entries := decodeListing(t, raw)
	if len(entries) != 1 {
		t.Fatalf("entries = %v, want the one secret", entries)
	}
	if got := slices.Sorted(maps.Keys(entries[0])); !slices.Equal(got, []string{"name", "type", "updatedAt"}) {
		t.Fatalf("entry fields = %v, want exactly name, type and updatedAt", got)
	}
	if entries[0]["name"] != "arbor-main" || entries[0]["type"] != defaultType {
		t.Fatalf("entry = %v, want name arbor-main of type %s", entries[0], defaultType)
	}
	updated, ok := entries[0]["updatedAt"].(string)
	if !ok {
		t.Fatalf("updatedAt = %v, want a string", entries[0]["updatedAt"])
	}
	if _, err := time.Parse(time.RFC3339, updated); err != nil || !strings.HasSuffix(updated, "Z") {
		t.Fatalf("updatedAt = %q, want RFC 3339 in UTC", updated)
	}
}

func TestVaultListJSONKeepsAnEmptyListAsAnArray(t *testing.T) {
	useVaultState(t)
	if _, err := runVaultVerb(t, verbSentinel, verbSet, map[string]string{paramName: "arbor-main"}); err != nil {
		t.Fatal(err)
	}
	if _, err := runVaultVerb(t, "", verbRemove, map[string]string{paramName: "arbor-main"}); err != nil {
		t.Fatal(err)
	}
	raw := runVaultListJSON(t)
	if !strings.Contains(string(raw), `"entries":[]`) {
		t.Fatalf("empty list --json = %s, want entries as []", raw)
	}
}

func TestVaultListJSONNamesTheKeyPlaceAndWhyTheFileHoldsIt(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	if _, err := runVaultVerb(t, verbSentinel, verbSet, map[string]string{paramName: "arbor-main"}); err != nil {
		t.Fatal(err)
	}
	key, _ := decodeListing(t, runVaultListJSON(t))
	keyFile := filepath.Join(vault.DefaultDir(), "vault.key")
	if key["place"] != placeFile || key["path"] != keyFile {
		t.Fatalf("key = %v, want the key file %s", key, keyFile)
	}
	if key["fallback"] != fallbackUnavailable {
		t.Fatalf("key fallback = %v, want %s", key["fallback"], fallbackUnavailable)
	}
}

func TestVaultListJSONNamesTheKeyringAccountWhenItAnswers(t *testing.T) {
	useVaultState(t)
	if _, err := runVaultVerb(t, verbSentinel, verbSet, map[string]string{paramName: "arbor-main"}); err != nil {
		t.Fatal(err)
	}
	key, _ := decodeListing(t, runVaultListJSON(t))
	if key["place"] != placeKeyring || key["account"] != vaultKeyAccount(t) {
		t.Fatalf("key = %v, want the keyring account %s", key, vaultKeyAccount(t))
	}
	if _, named := key["fallback"]; named {
		t.Fatalf("key = %v, want no fallback when the keyring answers", key)
	}
}

func TestTheListingStampsEachUpdateInUTC(t *testing.T) {
	paris := time.FixedZone("UTC+2", 2*60*60)
	listing := newListing(vault.KeyHome{Keyring: true}, []vault.Info{{Name: "arbor-main", Type: "secret", UpdatedAt: time.Date(2026, 12, 26, 10, 30, 0, 0, paris)}})
	if got := listing.Entries[0].UpdatedAt; got != "2026-12-26T08:30:00Z" {
		t.Fatalf("updatedAt = %q, want the UTC instant", got)
	}
}
