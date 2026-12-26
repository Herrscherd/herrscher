package usage

import (
	"context"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const acmeIssuer = "Acme"

type renewingReader struct {
	renewedAt time.Time
}

func (r renewingReader) read(context.Context, contracts.ProbeAccess) (contracts.LimitReport, error) {
	return contracts.LimitReport{Limits: []contracts.Limit{{Window: contracts.LimitFiveHour, UsedPercent: 10}}, RenewedAt: r.renewedAt}, nil
}

func TestASubscriptionReadingKeepsItsRenewalAndIssuer(t *testing.T) {
	renewed := testNow().Add(-48 * time.Hour)
	cache := &LimitsCache{Now: clock(testNow())}
	target := Target{Vendor: "banyan", Read: renewingReader{renewedAt: renewed}.read, Auth: AuthSubscription, Issuer: acmeIssuer}
	got := cache.Read(context.Background(), []Target{target})[0]
	if !got.RenewedAt.Equal(renewed) || got.Issuer != acmeIssuer {
		t.Fatalf("subscription read = renewedAt %v issuer %q, want %v and Acme", got.RenewedAt, got.Issuer, renewed)
	}
}

func TestAKeyReadingNeverServesItsRenewal(t *testing.T) {
	cache := &LimitsCache{Now: clock(testNow())}
	target := Target{Vendor: "banyan", Read: renewingReader{renewedAt: testNow().Add(-time.Hour)}.read, Auth: AuthKey, Issuer: acmeIssuer}
	got := cache.Read(context.Background(), []Target{target})[0]
	if !got.RenewedAt.IsZero() || got.Issuer != acmeIssuer {
		t.Fatalf("key read = renewedAt %v issuer %q, want no renewal and Acme", got.RenewedAt, got.Issuer)
	}
}

func TestAFutureRenewalIsDropped(t *testing.T) {
	cache := &LimitsCache{Now: clock(testNow())}
	target := Target{Vendor: "banyan", Read: renewingReader{renewedAt: testNow().Add(time.Hour)}.read, Auth: AuthSubscription}
	got := cache.Read(context.Background(), []Target{target})[0]
	if !got.RenewedAt.IsZero() {
		t.Fatalf("future renewal %v served", got.RenewedAt)
	}
}

func TestKnownLimitsCarryTheRenewalAndIssuerOfTheTarget(t *testing.T) {
	renewed := testNow().Add(-time.Hour)
	cache := &LimitsCache{Now: clock(testNow())}
	target := Target{Vendor: "banyan", Read: renewingReader{renewedAt: renewed}.read, Auth: AuthSubscription, Issuer: acmeIssuer}
	cache.Read(context.Background(), []Target{target})
	got := cache.Known([]Target{target})[0]
	if !got.RenewedAt.Equal(renewed) || got.Issuer != acmeIssuer {
		t.Fatalf("known limits = renewedAt %v issuer %q", got.RenewedAt, got.Issuer)
	}
}

func TestAKeyTargetKnownLimitsNeverCarryARenewal(t *testing.T) {
	cache := &LimitsCache{Now: clock(testNow())}
	subscription := Target{Vendor: "banyan", Read: renewingReader{renewedAt: testNow().Add(-time.Hour)}.read, Auth: AuthSubscription}
	cache.Read(context.Background(), []Target{subscription})
	key := subscription
	key.Auth = AuthKey
	if got := cache.Known([]Target{key})[0]; !got.RenewedAt.IsZero() {
		t.Fatalf("key target known renewal %v served", got.RenewedAt)
	}
}
