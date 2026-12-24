package usage

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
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

func TestBalanceKeepsAnAccountWhoseLimitsCannotBeRead(t *testing.T) {
	reporter := limitedReporter(Needs{}, readsFrom(map[contracts.ProfileName]limitRead{
		"work":  {err: errors.New("vendor unreachable")},
		"perso": {used: 10},
	}), "", "work", "perso")

	got := reporter.Balance(t.Context(), fakeKind, "work")
	if got.Outcome != ChoiceKept || got.From != "work" {
		t.Fatalf("Balance = %+v, want the planned account kept", got)
	}
}

func TestBalanceReportsNoQuotaWhenEveryAccountIsSpent(t *testing.T) {
	reporter := limitedReporter(Needs{}, readsFrom(map[contracts.ProfileName]limitRead{
		"":      {used: 100},
		"work":  {used: 100},
		"perso": {used: 100},
	}), "", "work", "perso")

	got := reporter.Balance(t.Context(), fakeKind, "work")
	if got.Outcome != ChoiceNoQuota || got.From != "work" {
		t.Fatalf("Balance = %+v, want no quota with the planned account named", got)
	}
}

func TestBalanceKeepsThePlannedAccountWhenAnotherAccountCannotBeRead(t *testing.T) {
	reporter := limitedReporter(Needs{}, readsFrom(map[contracts.ProfileName]limitRead{
		"work":  {used: 100},
		"perso": {err: errors.New("vendor unreachable")},
	}), "", "work", "perso")

	got := reporter.Balance(t.Context(), fakeKind, "work")
	if got.Outcome != ChoiceKept || got.From != "work" {
		t.Fatalf("Balance = %+v, want the planned account kept with no no-quota verdict", got)
	}
}

func TestBalanceReadsTheLimitsAgainInsteadOfServingATwoMinuteReading(t *testing.T) {
	reads := map[contracts.ProfileName]limitRead{"work": {used: 10}, "perso": {used: 10}}
	at := fakeAt()
	reporter := limitedReporter(Needs{Limits: &LimitsCache{Now: func() time.Time { return at }}}, readsFrom(reads), "work", "perso")
	reporter.Balance(t.Context(), fakeKind, "work")

	at = at.Add(2 * time.Minute)
	reads["work"] = limitRead{used: 100}
	got := reporter.Balance(t.Context(), fakeKind, "work")
	want := Choice{Outcome: ChoiceSwitched, From: "work", To: "perso"}
	if got != want {
		t.Fatalf("Balance = %+v after a two minute reading, want %+v: the limits are read again", got, want)
	}
}

func TestDefaultFirstPutsTheDefaultProfileFirst(t *testing.T) {
	targets := []Target{
		{Vendor: fakeKind, Account: "perso"},
		{Vendor: fakeKind, Account: "work", Default: true},
	}
	got := defaultFirst(targets)
	if got[0].Account != "work" || got[1].Account != "perso" {
		t.Fatalf("order = %q, %q; want the default profile first", got[0].Account, got[1].Account)
	}
}

func TestDefaultFirstMakesTheNativeLoginTheDefaultWhenNoProfileIs(t *testing.T) {
	targets := []Target{
		{Vendor: fakeKind, Account: "perso"},
		{Vendor: fakeKind, Account: ""},
	}
	got := defaultFirst(targets)
	if got[0].Account != "" || !got[0].Default || got[1].Default {
		t.Fatalf("targets = %+v, want the native login first and marked default", got)
	}
}
