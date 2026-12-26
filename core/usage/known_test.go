package usage

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func noVendorRead(t *testing.T) contracts.LimitReader {
	t.Helper()
	return func(context.Context, contracts.ProbeAccess) (contracts.LimitReport, error) {
		t.Fatal("Known asked a vendor")
		return contracts.LimitReport{}, nil
	}
}

func TestKnownServesACachedReadingWithoutAskingAVendor(t *testing.T) {
	now := testNow()
	reader := &fakeReader{limits: []contracts.Limit{{Window: contracts.LimitWeekly, UsedPercent: 30}}}
	cache := &LimitsCache{Now: func() time.Time { return now }}
	cache.Read(context.Background(), []Target{{Vendor: "banyan", Account: "work", Read: reader.read}})

	got := cache.Known([]Target{{Vendor: "banyan", Account: "work", Read: noVendorRead(t)}})
	if len(got) != 1 || got[0].Status != LimitsReady || len(got[0].Limits) != 1 {
		t.Fatalf("Known = %+v, want the cached reading", got)
	}
}

func TestKnownGivesNoStatusToAReadingPastItsStaleWindow(t *testing.T) {
	now := testNow()
	reader := &fakeReader{limits: []contracts.Limit{{UsedPercent: 10}}}
	cache := &LimitsCache{Now: func() time.Time { return now }}
	cache.Read(context.Background(), []Target{{Vendor: "banyan", Read: reader.read}})

	now = testNow().Add(LimitsStaleTTL + time.Second)
	got := cache.Known([]Target{{Vendor: "banyan", Read: noVendorRead(t)}})
	if len(got) != 1 || got[0].Status != 0 || got[0].Limits != nil {
		t.Fatalf("Known = %+v, want no status for an old reading", got)
	}
}

func TestKnownGivesNoStatusToAnAccountNeverRead(t *testing.T) {
	cache := &LimitsCache{Now: testNow}
	got := cache.Known([]Target{{Vendor: "banyan", Account: "home", Read: noVendorRead(t)}})
	if len(got) != 1 || got[0].Status != 0 || got[0].Vendor != "banyan" || got[0].Account != "home" {
		t.Fatalf("Known = %+v, want the account with no status", got)
	}
}

func TestKnownShowsARecentFailure(t *testing.T) {
	now := testNow()
	reader := &fakeReader{err: errors.New("timeout")}
	cache := &LimitsCache{Now: func() time.Time { return now }}
	cache.Read(context.Background(), []Target{{Vendor: "banyan", Read: reader.read}})

	now = testNow().Add(time.Second)
	got := cache.Known([]Target{{Vendor: "banyan", Read: noVendorRead(t)}})
	if len(got) != 1 || got[0].Status != LimitsFailed {
		t.Fatalf("Known = %+v, want the recent failure", got)
	}
}
