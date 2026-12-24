package usage

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAuthModeJSONRoundTrip(t *testing.T) {
	for _, mode := range []AuthMode{AuthSubscription, AuthKey} {
		raw, err := json.Marshal(mode)
		if err != nil {
			t.Fatalf("Marshal(%v): %v", mode, err)
		}
		var back AuthMode
		if err := json.Unmarshal(raw, &back); err != nil || back != mode {
			t.Fatalf("round trip = %v, %v; raw %s", back, err, raw)
		}
	}
	if err := new(AuthMode).UnmarshalText([]byte("token")); !errors.Is(err, ErrUnknownValue) {
		t.Fatalf("UnmarshalText(token) error = %v, want ErrUnknownValue", err)
	}
}

func TestSnapshotWireCarriesAuthMode(t *testing.T) {
	snapshot := Snapshot{Range: Ranges()[0], Limits: []AccountLimits{{Vendor: "banyan", Account: "work", Auth: AuthKey, Status: LimitsReady}}}
	raw, err := Encode(snapshot)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if !strings.Contains(string(raw), `"authMode":"key"`) {
		t.Fatalf("wire %s lacks authMode key", raw)
	}
	back, err := Decode(raw)
	if err != nil || len(back.Limits) != 1 || back.Limits[0].Auth != AuthKey {
		t.Fatalf("Decode = %+v, %v; want Auth key", back.Limits, err)
	}
}

func TestSnapshotWireOmitsUnsetAuthMode(t *testing.T) {
	snapshot := Snapshot{Range: Ranges()[0], Limits: []AccountLimits{{Vendor: "banyan", Status: LimitsReady}}}
	raw, err := Encode(snapshot)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if strings.Contains(string(raw), "authMode") {
		t.Fatalf("wire %s carries an authMode although none was set", raw)
	}
}

func TestReadStampsTheAuthModeOfTheTargetEvenFromCache(t *testing.T) {
	reader := &fakeReader{limits: []contracts.Limit{{Window: contracts.LimitFiveHour, UsedPercent: 10}}}
	cache := &LimitsCache{Now: clock(testNow())}
	first := cache.Read(context.Background(), []Target{{Vendor: "banyan", Account: "work", Auth: AuthKey, Read: reader.read}})
	second := cache.Read(context.Background(), []Target{{Vendor: "banyan", Account: "work", Auth: AuthSubscription, Read: reader.read}})
	if first[0].Auth != AuthKey {
		t.Fatalf("first read Auth = %v, want key", first[0].Auth)
	}
	if second[0].Auth != AuthSubscription {
		t.Fatalf("cached read Auth = %v, want subscription", second[0].Auth)
	}
	if reader.calls != 1 {
		t.Fatalf("reader calls = %d, want the second read served from cache", reader.calls)
	}
}

func TestAnAPIKeyWinsOverTheLogin(t *testing.T) {
	if got := AuthModeWith(true); got != AuthKey {
		t.Errorf("with a key = %v, want key", got)
	}
	if got := AuthModeWith(false); got != AuthSubscription {
		t.Errorf("without a key = %v, want subscription", got)
	}
}
