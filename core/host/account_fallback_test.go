package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/state"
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

func newFallbackSource(t *testing.T, read contracts.LimitReader, profiles ...string) *usageSource {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.DeclareWithLimits(&contracts.Default, read)
	store := accounts.Store{Root: t.TempDir()}
	for _, name := range profiles {
		if _, err := store.Create(backendfixture.Kind, contracts.ProfileName(name)); err != nil {
			t.Fatalf("create profile %s: %v", name, err)
		}
	}
	now := time.Date(2026, time.November, 9, 12, 0, 0, 0, time.UTC)
	return &usageSource{
		accounts: store,
		limits:   &usage.LimitsCache{Now: func() time.Time { return now }},
	}
}

func TestBalanceMovesANewSessionOffASpentAccount(t *testing.T) {
	source := newFallbackSource(t, readsFrom(map[contracts.ProfileName]limitRead{
		"work":  {used: 100},
		"perso": {used: 10},
	}), "work", "perso")
	fallback := newAccountFallback(source, nil)

	got := fallback.Balance(t.Context(), backendfixture.Kind, "work")
	want := usage.Choice{Outcome: usage.ChoiceSwitched, From: "work", To: "perso"}
	if got != want {
		t.Fatalf("Balance = %+v, want %+v", got, want)
	}
}

func TestBalanceKeepsAnAccountWhoseLimitsCannotBeRead(t *testing.T) {
	source := newFallbackSource(t, readsFrom(map[contracts.ProfileName]limitRead{
		"work":  {err: errors.New("vendor unreachable")},
		"perso": {used: 10},
	}), "work", "perso")
	fallback := newAccountFallback(source, nil)

	got := fallback.Balance(t.Context(), backendfixture.Kind, "work")
	if got.Outcome != usage.ChoiceKept || got.From != "work" {
		t.Fatalf("Balance = %+v, want the planned account kept", got)
	}
}

func TestBalanceReportsNoQuotaWhenEveryAccountIsSpent(t *testing.T) {
	source := newFallbackSource(t, readsFrom(map[contracts.ProfileName]limitRead{
		"":      {used: 100},
		"work":  {used: 100},
		"perso": {used: 100},
	}), "work", "perso")
	fallback := newAccountFallback(source, nil)

	got := fallback.Balance(t.Context(), backendfixture.Kind, "work")
	if got.Outcome != usage.ChoiceNoQuota || got.From != "work" {
		t.Fatalf("Balance = %+v, want no quota with the planned account named", got)
	}
}

func TestBalanceKeepsThePlannedAccountWhenAnotherAccountCannotBeRead(t *testing.T) {
	source := newFallbackSource(t, readsFrom(map[contracts.ProfileName]limitRead{
		"work":  {used: 100},
		"perso": {err: errors.New("vendor unreachable")},
	}), "work", "perso")
	fallback := newAccountFallback(source, nil)

	got := fallback.Balance(t.Context(), backendfixture.Kind, "work")
	if got.Outcome != usage.ChoiceKept || got.From != "work" {
		t.Fatalf("Balance = %+v, want the planned account kept with no no-quota verdict", got)
	}
}

func TestBalanceReadsTheLimitsAgainInsteadOfServingATwoMinuteReading(t *testing.T) {
	reads := map[contracts.ProfileName]limitRead{"work": {used: 10}, "perso": {used: 10}}
	source := newFallbackSource(t, readsFrom(reads), "work", "perso")
	at := time.Date(2026, time.November, 9, 12, 0, 0, 0, time.UTC)
	source.limits.Now = func() time.Time { return at }
	fallback := newAccountFallback(source, nil)
	fallback.Balance(t.Context(), backendfixture.Kind, "work")

	at = at.Add(2 * time.Minute)
	reads["work"] = limitRead{used: 100}
	got := fallback.Balance(t.Context(), backendfixture.Kind, "work")
	want := usage.Choice{Outcome: usage.ChoiceSwitched, From: "work", To: "perso"}
	if got != want {
		t.Fatalf("Balance = %+v after a two minute reading, want %+v: the limits are read again", got, want)
	}
}

const otherKind = "otherbackend"

func TestBalanceNeverTakesAnAccountOfAnotherVendor(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	source := newFallbackSource(t, readsFrom(map[contracts.ProfileName]limitRead{
		"":     {used: 100},
		"work": {used: 100},
	}), "work")
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: otherKind, Category: contracts.CategoryBackend},
		Limits:   readsFrom(map[contracts.ProfileName]limitRead{"perso": {used: 0}}),
		Declaration: &contracts.BackendDeclaration{
			Home: contracts.HomeDeclaration{Env: "OTHERBACKEND_HOME", Dir: ".otherbackend"},
		},
	})
	if _, err := (accounts.Store{Root: source.accounts.Root}).Create(otherKind, "perso"); err != nil {
		t.Fatalf("create other profile: %v", err)
	}
	fallback := newAccountFallback(source, nil)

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
	source := newFallbackSource(t, block, "work", "perso")
	fallback := newAccountFallback(source, nil)
	fallback.timeout = 10 * time.Millisecond
	source.limits.Timeout = fallback.timeout

	got := fallback.Balance(t.Context(), backendfixture.Kind, "work")
	if got.Outcome != usage.ChoiceKept {
		t.Fatalf("Balance = %+v, want the planned account kept after the timeout", got)
	}
}

func TestDefaultFirstPutsTheDefaultProfileFirst(t *testing.T) {
	targets := []usage.Target{
		{Vendor: backendfixture.Kind, Account: "perso"},
		{Vendor: backendfixture.Kind, Account: "work", Default: true},
	}
	got := defaultFirst(targets)
	if got[0].Account != "work" || got[1].Account != "perso" {
		t.Fatalf("order = %q, %q; want the default profile first", got[0].Account, got[1].Account)
	}
}

func TestDefaultFirstMakesTheNativeLoginTheDefaultWhenNoProfileIs(t *testing.T) {
	targets := []usage.Target{
		{Vendor: backendfixture.Kind, Account: "perso"},
		{Vendor: backendfixture.Kind, Account: ""},
	}
	got := defaultFirst(targets)
	if got[0].Account != "" || !got[0].Default || got[1].Default {
		t.Fatalf("targets = %+v, want the native login first and marked default", got)
	}
}

type sendRecorder struct {
	labeledAdmin

	sent []string
}

func (r *sendRecorder) Send(_ context.Context, _, content string) error {
	r.sent = append(r.sent, content)
	return nil
}

func TestNoticeReachesTheGatewayOfTheHomeAsATypedNotice(t *testing.T) {
	gateway := newNoticeGateway()
	notices := newGatewayNotices([]Deps{{Gateway: gateway, Admin: labeledAdmin{"chat"}}}, nil)
	notice := contracts.Notice{Code: contracts.CodeAccountFallback, Args: []contracts.Arg{contracts.Text("From", "work"), contracts.Text("To", "perso")}}

	notices.Notify(t.Context(), "", state.HomeRef{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, notice)

	record := awaitNotice(t, gateway)
	if record.conv.ID != "chan-1" || record.notice.Code != contracts.CodeAccountFallback || record.lang != i18n.English {
		t.Fatalf("delivered %+v, want the notice for chan-1 in English", record)
	}
}

func TestNoticeIsDroppedWhenTheGatewayHasNoSink(t *testing.T) {
	admin := &sendRecorder{}
	notices := newGatewayNotices([]Deps{{Gateway: fakeGateway{}, Admin: admin}}, nil)
	notice := contracts.Notice{Code: contracts.CodeAccountFallback, Args: []contracts.Arg{contracts.Text("From", "work"), contracts.Text("To", "perso")}}

	notices.Notify(t.Context(), "", state.HomeRef{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, notice)
	notices.Wait()

	if len(admin.sent) != 0 {
		t.Fatalf("sent %q, want no text: a gateway without a notice sink gets no account notice", admin.sent)
	}
}

func TestAccountFallbackStaysOffWithoutTheConfigFlag(t *testing.T) {
	reads := 0
	source := newFallbackSource(t, func(context.Context, contracts.ProbeAccess) (contracts.LimitReport, error) {
		reads++
		return contracts.LimitReport{Limits: []contracts.Limit{{UsedPercent: 100}}}, nil
	}, "work", "perso")

	if fallback := accountFallbackFor(config.Config{}, source, nil, nil); fallback != nil {
		fallback.Balance(t.Context(), backendfixture.Kind, "work")
	}

	if reads != 0 {
		t.Fatalf("limits read %d times with the fallback off, want never", reads)
	}
}

func TestAccountFallbackIsWiredWhenTheConfigFlagIsOn(t *testing.T) {
	on := true
	cfg := config.Config{Accounts: &config.AccountsConfig{Fallback: &on}}
	if fallback := accountFallbackFor(cfg, nil, nil, nil); fallback == nil {
		t.Fatal("fallback is nil with accounts.fallback on, want it wired")
	}
}

type fallbackPostedSink struct {
	fakeGateway

	calls int
}

func (s *fallbackPostedSink) Notify(context.Context, contracts.Conversation, i18n.Language, contracts.Notice) (contracts.MessageID, error) {
	s.calls++
	return "", contracts.ErrNoticeFallbackPosted
}

func TestNoticeIsNotResentWhenTheGatewayPostedItsFallback(t *testing.T) {
	gateway := &fallbackPostedSink{}
	admin := &sendRecorder{}
	notices := newGatewayNotices([]Deps{{Gateway: gateway, Admin: admin}}, nil)
	notice := contracts.Notice{Code: contracts.CodeAccountNoQuota, Args: []contracts.Arg{contracts.Text("Backend", backendfixture.Kind), contracts.Text("Account", "work")}}

	notices.Notify(t.Context(), "", state.HomeRef{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, notice)
	notices.Wait()

	if gateway.calls != 1 || len(admin.sent) != 0 {
		t.Fatalf("notify calls %d, sent %q: the gateway's fallback counts as delivered, nothing is sent again", gateway.calls, admin.sent)
	}
}

type stalledNoticeSink struct {
	fakeGateway

	release chan struct{}
}

func (s *stalledNoticeSink) Notify(ctx context.Context, _ contracts.Conversation, _ i18n.Language, _ contracts.Notice) (contracts.MessageID, error) {
	select {
	case <-s.release:
	case <-ctx.Done():
	}
	return "", nil
}

func TestAStalledGatewayDoesNotHoldTheCallerOfAnAccountNotice(t *testing.T) {
	gateway := &stalledNoticeSink{release: make(chan struct{})}
	notices := newGatewayNotices([]Deps{{Gateway: gateway, Admin: &sendRecorder{}}}, nil)
	t.Cleanup(func() {
		close(gateway.release)
		notices.Wait()
	})
	notice := contracts.Notice{Code: contracts.CodeAccountFallback, Args: []contracts.Arg{contracts.Text("From", "work"), contracts.Text("To", "perso")}}
	returned := make(chan struct{})

	go func() {
		notices.Notify(t.Context(), "", state.HomeRef{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, notice)
		close(returned)
	}()

	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("Notify waited for a stalled gateway, the caller must not be held")
	}
}
