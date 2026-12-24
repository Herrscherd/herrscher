package host

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
)

type fakeForge struct {
	contracts.Forge

	connection contracts.ForgeConnection
	connErr    error
	connects   int
	permission contracts.RepoPermission
	accessErr  error
	asked      []contracts.ForgeRepoRef
}

func (f *fakeForge) Connection(context.Context) (contracts.ForgeConnection, error) {
	f.connects++
	return f.connection, f.connErr
}

func (f *fakeForge) RepoAccess(_ context.Context, repo contracts.ForgeRepoRef) (contracts.RepoPermission, error) {
	f.asked = append(f.asked, repo)
	return f.permission, f.accessErr
}

type manualClock struct {
	now time.Time
}

func (c *manualClock) Now() time.Time {
	return c.now
}

func openingWith(forge contracts.Forge, err error) forgeOpener {
	return func(context.Context, contracts.ForgeHost) (contracts.Forge, error) {
		return forge, err
	}
}

func probeOnce(t *testing.T, open forgeOpener, origin string) (contracts.ProbeReport, health.Facts) {
	t.Helper()
	return forgeRun(open, testForgeHost(), origin, sessionRepoAccess)(context.Background(), false)
}

func testForgeHost() contracts.ForgeHost {
	host, err := contracts.ParseForgeHost("forge.example.test")
	if err != nil {
		panic(err)
	}
	return host
}

type stubConnectionCredentials struct{}

func (stubConnectionCredentials) Token(context.Context, contracts.ForgeHost) (contracts.ForgeToken, error) {
	return contracts.ForgeToken{}, contracts.ErrForgeNotConnected
}

func (stubConnectionCredentials) Invalidate(context.Context, contracts.ForgeHost) {}

func connectedAs(remaining int) *fakeForge {
	return &fakeForge{connection: contracts.ForgeConnection{Login: "octo", Source: contracts.TokenSourceSaved, RateLimit: contracts.ForgeRateLimit{Remaining: remaining, Reset: time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)}}}
}

func sameNotice(got, want contracts.Notice) bool {
	return got.Code == want.Code && slices.Equal(got.Args, want.Args)
}

func TestForgeStateFollowsTheConnection(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		want       contracts.HealthState
		wantDetail contracts.Code
	}{
		{name: "not connected warns", err: fmt.Errorf("probe: %w", contracts.ErrForgeNotConnected), want: contracts.HealthDegraded, wantDetail: contracts.CodeHealthNotLoggedIn},
		{name: "refused credential is an error", err: contracts.ErrForgeUnauthorized, want: contracts.HealthDown, wantDetail: contracts.CodeHealthCredentialsRefused},
		{name: "rate limited is an error", err: &contracts.ForgeRateLimitedError{}, want: contracts.HealthDown, wantDetail: contracts.CodeHealthRateLimited},
		{name: "other failure is unreachable", err: errors.New("dial tcp: refused"), want: contracts.HealthDown, wantDetail: contracts.CodeHealthUnreachable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report, _ := probeOnce(t, openingWith(&fakeForge{connErr: tt.err}, nil), "")
			if report.State != tt.want {
				t.Errorf("state = %v, want %v", report.State, tt.want)
			}
			if report.Detail.Code != tt.wantDetail {
				t.Errorf("detail = %v, want %v", report.Detail.Code, tt.wantDetail)
			}
		})
	}
}

func TestConnectedAccountReportsItsLogin(t *testing.T) {
	report, facts := probeOnce(t, openingWith(connectedAs(4000), nil), "")
	want := contracts.Notice{Code: contracts.CodeHealthSignedInAs, Args: []contracts.Arg{contracts.Text("Name", "octo")}}
	if report.State != contracts.HealthOK || !sameNotice(report.Detail, want) {
		t.Fatalf("report = %+v, want ok signed in as octo", report)
	}
	if facts.Forge == nil || facts.Forge.Source != contracts.TokenSourceSaved || facts.Forge.Quota == nil || facts.Forge.Quota.Remaining != 4000 {
		t.Errorf("facts = %+v, want the source and the quota", facts.Forge)
	}
}

func TestLowRateLimitWarnsBelowOneHundredRequests(t *testing.T) {
	tests := []struct {
		name      string
		remaining int
		want      contracts.HealthState
	}{
		{name: "exactly one hundred is fine", remaining: 100, want: contracts.HealthOK},
		{name: "just under one hundred warns", remaining: 99, want: contracts.HealthDegraded},
		{name: "exhausted warns", remaining: 0, want: contracts.HealthDegraded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report, _ := probeOnce(t, openingWith(connectedAs(tt.remaining), nil), "")
			if report.State != tt.want {
				t.Errorf("state = %v, want %v", report.State, tt.want)
			}
		})
	}
}

func TestLowRateLimitKeepsTheLoginBesideTheWarning(t *testing.T) {
	report, facts := probeOnce(t, openingWith(connectedAs(12), nil), "")
	if report.State != contracts.HealthDegraded || report.Detail.Code != contracts.CodeHealthRateLimited {
		t.Errorf("report = %+v, want degraded with the rate limit warning", report)
	}
	if facts.Forge == nil || facts.Forge.Login != "octo" {
		t.Errorf("facts = %+v, want the login kept beside the warning", facts.Forge)
	}
}

func TestUnknownQuotaIsNeitherZeroNorAWarning(t *testing.T) {
	forge := &fakeForge{connection: contracts.ForgeConnection{Login: "octo", Source: contracts.TokenSourceSaved}}
	report, facts := probeOnce(t, openingWith(forge, nil), "")
	if report.State != contracts.HealthOK {
		t.Errorf("state = %v, want ok: a forge that sent no rate limit is not exhausted", report.State)
	}
	if facts.Forge == nil || facts.Forge.Quota != nil {
		t.Errorf("facts = %+v, want no quota", facts.Forge)
	}
}

func TestNoSessionRepoAsksForNoPermission(t *testing.T) {
	forge := connectedAs(4000)
	_, facts := probeOnce(t, openingWith(forge, nil), "")
	if len(forge.asked) != 0 || facts.Forge.Repo != "" {
		t.Errorf("asked %v and reported repo %q, want neither", forge.asked, facts.Forge.Repo)
	}
}

func TestNonForgeOriginIsSkipped(t *testing.T) {
	forge := connectedAs(4000)
	_, facts := probeOnce(t, openingWith(forge, nil), "https://other.example.test/octo/herrscher.git")
	if len(forge.asked) != 0 || facts.Forge.Repo != "" {
		t.Errorf("asked %v and reported repo %q, want neither", forge.asked, facts.Forge.Repo)
	}
}

func TestSessionRepoReportsThePermissionOnTheForge(t *testing.T) {
	forge := connectedAs(4000)
	forge.permission = contracts.PermissionWrite
	_, facts := probeOnce(t, openingWith(forge, nil), "git@forge.example.test:octo/herrscher.git")
	if len(forge.asked) != 1 {
		t.Fatalf("RepoAccess asked %d times, want once", len(forge.asked))
	}
	if facts.Forge.Repo != "octo/herrscher" || facts.Forge.Permission == nil || *facts.Forge.Permission != contracts.PermissionWrite {
		t.Errorf("repo = %q permission = %v, want octo/herrscher write", facts.Forge.Repo, facts.Forge.Permission)
	}
}

func TestUnreadableRepoPermissionIsAWarningWithItsReason(t *testing.T) {
	forge := connectedAs(4000)
	forge.accessErr = contracts.ErrForgeNotFound
	report, facts := probeOnce(t, openingWith(forge, nil), "https://forge.example.test/octo/herrscher")
	if report.State != contracts.HealthDegraded {
		t.Errorf("state = %v, want degraded: a right that cannot be read is a warning", report.State)
	}
	want := contracts.Notice{Code: contracts.CodeHealthRepoAccessUnreadable, Args: []contracts.Arg{contracts.Text("Repo", "octo/herrscher"), contracts.Text("Reason", contracts.ErrForgeNotFound.Error())}}
	if !sameNotice(report.Detail, want) {
		t.Errorf("detail = %+v, want the repo and the reason of the failed right check", report.Detail)
	}
	if facts.Forge.Repo != "octo/herrscher" || facts.Forge.Permission != nil {
		t.Errorf("repo = %q permission = %v, want octo/herrscher with no permission", facts.Forge.Repo, facts.Forge.Permission)
	}
	if facts.Forge.RepoErr != contracts.ErrForgeNotFound.Error() {
		t.Errorf("repo error = %q, want the reason kept as a fact", facts.Forge.RepoErr)
	}
}

func TestDegradedForgeKeepsItsOwnDetailAndTheRepoReason(t *testing.T) {
	forge := connectedAs(12)
	forge.accessErr = contracts.ErrForgeNotFound
	report, facts := probeOnce(t, openingWith(forge, nil), "https://forge.example.test/octo/herrscher")
	if report.State != contracts.HealthDegraded || report.Detail.Code != contracts.CodeHealthRateLimited {
		t.Errorf("report = %+v, want degraded with the rate limit warning kept", report)
	}
	if facts.Forge == nil || facts.Forge.RepoErr != contracts.ErrForgeNotFound.Error() {
		t.Errorf("facts = %+v, want the repo reason kept beside the rate limit warning", facts.Forge)
	}
}

func TestSessionRepoWithoutAccessHasNoRepoReason(t *testing.T) {
	_, facts := probeOnce(t, openingWith(connectedAs(4000), nil), "https://forge.example.test/octo/herrscher")
	if facts.Forge == nil || facts.Forge.RepoErr != "" {
		t.Errorf("facts = %+v, want no repo reason when the right is read", facts.Forge)
	}
}

func TestFailedForgeProbeIsReprobedOnTheNextTick(t *testing.T) {
	tests := []struct {
		name    string
		openErr error
		connErr error
	}{
		{name: "not connected", connErr: contracts.ErrForgeNotConnected},
		{name: "refused credential", connErr: contracts.ErrForgeUnauthorized},
		{name: "rate limited", connErr: &contracts.ForgeRateLimitedError{}},
		{name: "unreachable forge", connErr: errors.New("dial tcp: refused")},
		{name: "no forge plugin", openErr: errors.New("no plugin")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clock := &manualClock{now: time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)}
			forge := connectedAs(4000)
			forge.connErr = tt.connErr
			openErr := tt.openErr
			open := func(context.Context, contracts.ForgeHost) (contracts.Forge, error) {
				if openErr != nil {
					return nil, openErr
				}
				return forge, nil
			}
			origin := "https://forge.example.test/octo/herrscher"
			run := newForgeCache(clock.Now).memo(forgeRun(open, testForgeHost(), origin, sessionRepoAccess), origin)
			if report, _ := run(context.Background(), false); report.State == contracts.HealthOK {
				t.Fatalf("first tick = %+v, want a failure", report)
			}
			openErr, forge.connErr = nil, nil
			clock.now = clock.now.Add(time.Second)
			report, facts := run(context.Background(), false)
			if report.State != contracts.HealthOK || facts.Forge == nil || facts.Forge.Login != "octo" {
				t.Fatalf("next tick = %+v, want the success shown at once", report)
			}
		})
	}
}

func TestFailedRepoReadIsRetriedOncePerMinute(t *testing.T) {
	start := time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)
	clock := &manualClock{now: start}
	forge := connectedAs(4000)
	forge.accessErr = contracts.ErrForgeNotFound
	origin := "https://forge.example.test/octo/herrscher"
	cache := newForgeCache(clock.Now)
	run := cache.memo(forgeRun(openingWith(forge, nil), testForgeHost(), origin, cache.repoAccess(sessionRepoAccess)), origin)
	for elapsed := time.Duration(0); elapsed <= 3*time.Minute; elapsed += 15 * time.Second {
		clock.now = start.Add(elapsed)
		run(context.Background(), false)
		if want := int(elapsed/time.Minute) + 1; len(forge.asked) != want {
			t.Fatalf("after %v RepoAccess asked %d times, want %d", elapsed, len(forge.asked), want)
		}
	}
	forge.accessErr = nil
	clock.now = start.Add(3*time.Minute + 15*time.Second)
	_, facts := run(context.Background(), false)
	if len(forge.asked) != 4 || facts.Forge == nil || facts.Forge.RepoErr == "" {
		t.Fatalf("between retries: asked %d times, repo error %v, want the failure held until the next retry", len(forge.asked), facts.Forge)
	}
	clock.now = start.Add(4 * time.Minute)
	report, facts := run(context.Background(), false)
	if len(forge.asked) != 5 || report.State != contracts.HealthOK || facts.Forge == nil || facts.Forge.RepoErr != "" {
		t.Fatalf("at the retry: asked %d times, report %+v facts %+v, want the right read and the report ok", len(forge.asked), report, facts.Forge)
	}
}

func TestForgeCredentialsReachTheProbe(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	var opened contracts.ForgeCredentials
	creds := stubConnectionCredentials{}
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: sessionforgetest.ForgeKind, Category: contracts.CategoryForge},
		Forge: func(_ context.Context, _ contracts.PluginConfig, _ contracts.ForgeHost, creds contracts.ForgeCredentials) (contracts.Forge, error) {
			opened = creds
			return connectedAs(4000), nil
		},
	})
	inputs := newHealthInputs(clitext.NewMessages(), runtimedir.Layout{}, "test", nil, nil, compactionPolicy{}, t.TempDir(), []connectors.ForgeConnection{{Name: "octo", Host: testForgeHost(), Credentials: creds}}, discardLogger())
	probes := forgeProbes(inputs)
	if len(probes) != 1 {
		t.Fatalf("forge probes = %d, want the forge probe", len(probes))
	}
	probes[0].Run(context.Background(), false)
	if opened != creds {
		t.Errorf("forge opened with %v, want the connection's own credentials", opened)
	}
}

func TestWatchedForgeFactsAreRefreshedEveryFiveMinutes(t *testing.T) {
	clock := &manualClock{now: time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)}
	forge := connectedAs(4000)
	cache := newForgeCache(clock.Now)
	run := cache.memo(forgeRun(openingWith(forge, nil), testForgeHost(), "https://forge.example.test/octo/herrscher", sessionRepoAccess), "https://forge.example.test/octo/herrscher")
	for _, step := range []struct {
		advance time.Duration
		want    int
	}{
		{advance: 0, want: 1},
		{advance: 4*time.Minute + 59*time.Second, want: 1},
		{advance: time.Second, want: 2},
		{advance: time.Minute, want: 2},
	} {
		clock.now = clock.now.Add(step.advance)
		run(context.Background(), false)
		if forge.connects != step.want {
			t.Fatalf("after %v the forge was asked %d times, want %d", clock.now, forge.connects, step.want)
		}
	}
}

func TestWatchedForgeFactsAreNotCachedForAnotherCheckout(t *testing.T) {
	clock := &manualClock{now: time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)}
	forge := connectedAs(4000)
	cache := newForgeCache(clock.Now)
	open := openingWith(forge, nil)
	cache.memo(forgeRun(open, testForgeHost(), "https://forge.example.test/octo/herrscher", sessionRepoAccess), "https://forge.example.test/octo/herrscher")(context.Background(), false)
	cache.memo(forgeRun(open, testForgeHost(), "https://forge.example.test/octo/other", sessionRepoAccess), "https://forge.example.test/octo/other")(context.Background(), false)
	if forge.connects != 2 {
		t.Errorf("forge asked %d times, want 2 for two checkouts", forge.connects)
	}
}

func TestOpenerFailureIsUnreachable(t *testing.T) {
	report, _ := probeOnce(t, openingWith(nil, errors.New("no plugin")), "")
	if report.State != contracts.HealthDown || report.Detail.Code != contracts.CodeHealthUnreachable {
		t.Errorf("report = %+v, want down and unreachable", report)
	}
}

func TestForgeProbesNeedCredentials(t *testing.T) {
	if probes := forgeProbes(healthInputs{}); probes != nil {
		t.Errorf("probes without credentials = %d, want none", len(probes))
	}
	if probes := forgeProbes(healthInputs{forges: []connectors.ForgeConnection{}}); probes != nil {
		t.Errorf("probes without connections = %d, want none", len(probes))
	}
}

func TestCheckoutOriginIsEmptyOutsideACheckout(t *testing.T) {
	if origin := CheckoutOrigin(context.Background(), t.TempDir()); origin != "" {
		t.Errorf("CheckoutOrigin() = %q, want empty outside a checkout", origin)
	}
}

func TestForgeProbeKeepsTheRateLimitResetOnBothStates(t *testing.T) {
	reset := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	limited := &fakeForge{connErr: &contracts.ForgeRateLimitedError{Reset: reset}}
	if _, facts := probeOnce(t, openingWith(limited, nil), ""); !facts.RateLimitReset().Equal(reset) {
		t.Errorf("down: RateLimitReset = %v, want %v", facts.RateLimitReset(), reset)
	}
	degraded := connectedAs(40)
	if _, facts := probeOnce(t, openingWith(degraded, nil), ""); !facts.RateLimitReset().Equal(degraded.connection.RateLimit.Reset) {
		t.Errorf("degraded: RateLimitReset = %v, want %v", facts.RateLimitReset(), degraded.connection.RateLimit.Reset)
	}
}
