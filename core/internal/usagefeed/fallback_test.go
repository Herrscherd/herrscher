package usagefeed

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/usage"
)

type limitRead struct {
	used float64
	err  error
}

func readsFrom(reads map[contracts.ProfileName]limitRead) contracts.LimitReader {
	return func(_ context.Context, access contracts.ProbeAccess) (contracts.LimitReport, error) {
		read, ok := reads[access.Account]
		switch {
		case !ok:
			return contracts.LimitReport{}, errors.New("no reading for the account")
		case read.err != nil:
			return contracts.LimitReport{}, read.err
		}
		return contracts.LimitReport{Limits: []contracts.Limit{{UsedPercent: read.used}}}, nil
	}
}

func accountsReading(t *testing.T, read contracts.LimitReader, profiles ...string) *payingAccounts {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	backendfixture.DeclareWithLimits(&plugin.Default, read)
	store := accounts.Store{Root: t.TempDir()}
	for _, name := range profiles {
		if _, err := store.Create(backendfixture.Kind, contracts.ProfileName(name)); err != nil {
			t.Fatalf("create profile %s: %v", name, err)
		}
	}
	return &payingAccounts{store: store}
}

func limitsReporter(paying *payingAccounts, timeout time.Duration) *usage.Reporter {
	now := time.Date(2026, time.November, 9, 12, 0, 0, 0, time.UTC)
	return usage.NewReporter(usage.Needs{
		Limits:  &usage.LimitsCache{Now: func() time.Time { return now }, Timeout: timeout},
		Targets: paying.targets,
	})
}

func TestBalanceMovesANewSessionOffASpentAccount(t *testing.T) {
	paying := accountsReading(t, readsFrom(map[contracts.ProfileName]limitRead{
		"work":  {used: 100},
		"perso": {used: 10},
	}), "work", "perso")
	fallback := newFallback(limitsReporter(paying, 0))

	got := fallback.Balance(t.Context(), backendfixture.Kind, "work")
	want := usage.Choice{Outcome: usage.ChoiceSwitched, From: "work", To: "perso"}
	if got != want {
		t.Fatalf("Balance = %+v, want %+v", got, want)
	}
}

const otherKind = "otherbackend"

func TestBalanceNeverTakesAnAccountOfAnotherVendor(t *testing.T) {
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	paying := accountsReading(t, readsFrom(map[contracts.ProfileName]limitRead{
		"":     {used: 100},
		"work": {used: 100},
	}), "work")
	plugin.Default.Register(plugin.Plugin{
		Manifest: contracts.Manifest{Kind: otherKind, Category: contracts.CategoryBackend},
		Limits:   readsFrom(map[contracts.ProfileName]limitRead{"perso": {used: 0}}),
		Declaration: &backend.Declaration{
			Home: backend.HomeDeclaration{Env: "OTHERBACKEND_HOME", Dir: ".otherbackend"},
		},
	})
	if _, err := (accounts.Store{Root: paying.store.Root}).Create(otherKind, "perso"); err != nil {
		t.Fatalf("create other profile: %v", err)
	}
	fallback := newFallback(limitsReporter(paying, 0))

	got := fallback.Balance(t.Context(), backendfixture.Kind, "work")
	if got.Outcome != usage.ChoiceNoQuota {
		t.Fatalf("Balance = %+v, want no quota: the other vendor's account is not taken", got)
	}
}

func TestBalanceGivesUpAtItsTimeoutAndKeepsTheAccount(t *testing.T) {
	block := func(ctx context.Context, _ contracts.ProbeAccess) (contracts.LimitReport, error) {
		<-ctx.Done()
		return contracts.LimitReport{}, ctx.Err()
	}
	paying := accountsReading(t, block, "work", "perso")
	const timeout = 10 * time.Millisecond
	fallback := newFallback(limitsReporter(paying, timeout))
	fallback.timeout = timeout

	got := fallback.Balance(t.Context(), backendfixture.Kind, "work")
	if got.Outcome != usage.ChoiceKept {
		t.Fatalf("Balance = %+v, want the planned account kept after the timeout", got)
	}
}

func TestAccountFallbackStaysOffWithoutTheConfigFlag(t *testing.T) {
	reads := 0
	paying := accountsReading(t, func(context.Context, contracts.ProbeAccess) (contracts.LimitReport, error) {
		reads++
		return contracts.LimitReport{Limits: []contracts.Limit{{UsedPercent: 100}}}, nil
	}, "work", "perso")

	if fallback := FallbackFor(config.Config{}, limitsReporter(paying, 0), nil); fallback != nil {
		fallback.Balance(t.Context(), backendfixture.Kind, "work")
	}

	if reads != 0 {
		t.Fatalf("limits read %d times with the fallback off, want never", reads)
	}
}

func TestAccountFallbackIsWiredWhenTheConfigFlagIsOn(t *testing.T) {
	on := true
	cfg := config.Config{Accounts: &config.AccountsConfig{Fallback: &on}}
	if fallback := FallbackFor(cfg, nil, nil); fallback == nil {
		t.Fatal("fallback is nil with accounts.fallback on, want it wired")
	}
}
