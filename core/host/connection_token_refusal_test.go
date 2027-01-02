package host

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
	"github.com/Herrscherd/herrscher/core/internal/usagefeed"
	"github.com/Herrscherd/herrscher/core/usage"
)

var errBackendStarted = errors.New("backend started")

type fakeTokenReader struct {
	limits []contracts.Limit
	err    error
	calls  int
	seen   string
}

func (f *fakeTokenReader) read(_ context.Context, access contracts.ProbeAccess) (contracts.LimitReport, error) {
	f.calls++
	f.seen = access.Getenv(backendfixture.TokenEnv)
	if f.seen == "" {
		return contracts.LimitReport{}, contracts.ErrLimitsUnavailable
	}
	if f.err != nil {
		return contracts.LimitReport{}, f.err
	}
	return contracts.LimitReport{Limits: f.limits}, nil
}

func refusedByVendor() error {
	return fmt.Errorf("%w: %w: 401 Unauthorized", contracts.ErrLimitsUnavailable, contracts.ErrLimitsUnauthorized)
}

func fixturePlugin(reader contracts.LimitReader) plugin.Plugin {
	return plugin.Plugin{
		Manifest: contracts.Manifest{Kind: backendfixture.Kind},
		Limits:   reader,
		Backend: func(context.Context, contracts.PluginConfig) (backend.Backend, error) {
			return nil, errBackendStarted
		},
	}
}

func tokenRefusal(ctx context.Context, req agentlaunch.Request, declared plugin.Plugin) error {
	req.Vendor = declared.Manifest.Kind
	req.Plugins = []plugin.Plugin{declared}
	if _, err := agentlaunch.Build(ctx, clitext.NewMessages(), req); !errors.Is(err, errBackendStarted) {
		return err
	}
	return nil
}

func exhaustedLimits() []contracts.Limit {
	return []contracts.Limit{{UsedPercent: 100}}
}

func TestUnreadableTokenLimitsDoNotRefuse(t *testing.T) {
	fx := isolateTokenTest(t)
	fx.declareWithToken(t, "testbackend:work")
	failing := func(context.Context, contracts.ProbeAccess) (contracts.LimitReport, error) {
		return contracts.LimitReport{}, contracts.ErrLimitsUnavailable
	}
	if err := tokenRefusal(t.Context(), agentlaunch.Request{Connection: "testbackend:work", Person: authz.LocalPersonID, Holder: fx.standing(), Limits: usagefeed.NewLimitsCache()}, fixturePlugin(failing)); err != nil {
		t.Fatalf("err = %v, want unavailable limits to start the session", err)
	}
}

func TestBuildBackendRefusesAnExhaustedTokenConnectionBeforeStarting(t *testing.T) {
	fx := isolateTokenTest(t)
	fx.declareWithToken(t, "testbackend:work")
	reader := &fakeTokenReader{limits: exhaustedLimits()}
	req := agentlaunch.Request{
		Vendor:     backendfixture.Kind,
		Connection: "testbackend:work",
		Person:     authz.LocalPersonID,
		Holder:     fx.standing(),
		Plugins:    []plugin.Plugin{fixturePlugin(reader.read)},
		Limits:     &usage.LimitsCache{Now: time.Now, Timeout: time.Second},
	}
	_, err := agentlaunch.Build(WithLocalOperator(t.Context()), clitext.NewMessages(), req)
	if !errors.Is(err, launchenv.ErrTokenExhausted) {
		t.Fatalf("err = %v, want the exhausted refusal before the backend starts", err)
	}
	if errors.Is(err, errBackendStarted) {
		t.Fatal("the backend started although the token is exhausted")
	}
}

func TestBuildBackendStartsAToken(t *testing.T) {
	fx := isolateTokenTest(t)
	fx.declareWithToken(t, "testbackend:work")
	reader := &fakeTokenReader{limits: []contracts.Limit{{UsedPercent: 20}}}
	req := agentlaunch.Request{
		Vendor:     backendfixture.Kind,
		Connection: "testbackend:work",
		Person:     authz.LocalPersonID,
		Holder:     fx.standing(),
		Plugins:    []plugin.Plugin{fixturePlugin(reader.read)},
		Limits:     &usage.LimitsCache{Now: time.Now, Timeout: time.Second},
	}
	_, err := agentlaunch.Build(WithLocalOperator(t.Context()), clitext.NewMessages(), req)
	if !errors.Is(err, errBackendStarted) {
		t.Fatalf("err = %v, want the backend to start with quota left", err)
	}
}

func TestRefusedTokenDoesNotStartTheBackend(t *testing.T) {
	fx := isolateTokenTest(t)
	fx.declareWithToken(t, "testbackend:work")
	reader := &fakeTokenReader{err: refusedByVendor()}
	req := agentlaunch.Request{
		Vendor:     backendfixture.Kind,
		Connection: "testbackend:work",
		Person:     authz.LocalPersonID,
		Holder:     fx.standing(),
		Plugins:    []plugin.Plugin{fixturePlugin(reader.read)},
		Limits:     &usage.LimitsCache{Now: time.Now, Timeout: time.Second},
	}
	_, err := agentlaunch.Build(t.Context(), clitext.NewMessages(), req)
	if !errors.Is(err, launchenv.ErrTokenRefused) {
		t.Fatalf("err = %v, want the refused token before the backend starts", err)
	}
	if errors.Is(err, errBackendStarted) {
		t.Fatal("the backend started with a refused token")
	}
}

func TestRefusedTokenIsReadAgainOnceReplaced(t *testing.T) {
	fx := isolateTokenTest(t)
	fx.declareWithToken(t, "testbackend:work")
	reader := &fakeTokenReader{err: refusedByVendor()}
	req := agentlaunch.Request{Connection: "testbackend:work", Person: authz.LocalPersonID, Holder: fx.standing(), Limits: &usage.LimitsCache{Now: time.Now, Timeout: time.Second}}
	declared := fixturePlugin(reader.read)
	if err := tokenRefusal(t.Context(), req, declared); !errors.Is(err, launchenv.ErrTokenRefused) {
		t.Fatalf("err = %v, want the refused token", err)
	}

	const renewed = "herrscher-sentinel-testbackend-oauth-renewed"
	if err := fx.tokens.Store(WithLocalOperator(t.Context()), "testbackend:work", renewed); err != nil {
		t.Fatal(err)
	}
	reader.err = nil
	reader.limits = []contracts.Limit{{UsedPercent: 20}}
	if err := tokenRefusal(t.Context(), req, declared); err != nil {
		t.Fatalf("err = %v, want the renewed token to start the session at once", err)
	}
	if reader.seen != renewed {
		t.Fatalf("the limit read saw %q, want the renewed token", reader.seen)
	}
}

func TestOtherLimitFailuresStartTheSession(t *testing.T) {
	failures := map[string]error{
		"network":      errors.New("dial tcp: connection refused"),
		"server error": fmt.Errorf("%w: 500 Internal Server Error", contracts.ErrLimitsUnavailable),
		"rate limited": fmt.Errorf("%w: 429 Too Many Requests", contracts.ErrLimitsUnavailable),
		"forbidden":    fmt.Errorf("%w: %w: 403", contracts.ErrLimitsUnavailable, errors.New("usage endpoint refused the request")),
	}
	for name, failure := range failures {
		t.Run(name, func(t *testing.T) {
			fx := isolateTokenTest(t)
			fx.declareWithToken(t, "testbackend:work")
			reader := &fakeTokenReader{err: failure}
			if err := tokenRefusal(t.Context(), agentlaunch.Request{Connection: "testbackend:work", Person: authz.LocalPersonID, Holder: fx.standing(), Limits: usagefeed.NewLimitsCache()}, fixturePlugin(reader.read)); err != nil {
				t.Fatalf("err = %v, want the session to start", err)
			}
		})
	}
}

func TestSlowReadWithTheOldTokenDoesNotRefuseTheRenewedOne(t *testing.T) {
	fx := isolateTokenTest(t)
	fx.declareWithToken(t, "testbackend:work")
	const renewed = "herrscher-sentinel-testbackend-oauth-renewed"
	release := make(chan struct{})
	started := make(chan string, 4)
	reader := func(ctx context.Context, access contracts.ProbeAccess) (contracts.LimitReport, error) {
		token := access.Getenv(backendfixture.TokenEnv)
		started <- token
		if token == tokenSentinel {
			select {
			case <-release:
			case <-ctx.Done():
			}
			return contracts.LimitReport{}, refusedByVendor()
		}
		return contracts.LimitReport{Limits: []contracts.Limit{{UsedPercent: 20}}}, nil
	}
	req := agentlaunch.Request{Connection: "testbackend:work", Person: authz.LocalPersonID, Holder: fx.standing(), Limits: &usage.LimitsCache{Now: time.Now, Timeout: time.Minute}}
	declared := fixturePlugin(reader)

	slow := make(chan error, 1)
	defer func() {
		close(release)
		if stale := <-slow; stale != nil {
			t.Logf("the read started with the old token ended with %v", stale)
		}
	}()
	go func() { slow <- tokenRefusal(t.Context(), req, declared) }()
	if got := nextLimitRead(t, started); got != tokenSentinel {
		t.Fatalf("the first read ran with %q, want the old token", got)
	}

	if err := fx.tokens.Store(t.Context(), "testbackend:work", renewed); err != nil {
		t.Fatal(err)
	}
	fresh := make(chan error, 1)
	go func() { fresh <- tokenRefusal(t.Context(), req, declared) }()
	select {
	case err := <-fresh:
		if err != nil {
			t.Fatalf("err = %v, want the renewed token to start the session while the old read is in flight", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the start with the renewed token joined the stale read and waited for it")
	}
	if got := nextLimitRead(t, started); got != renewed {
		t.Fatalf("the second read ran with %q, want the renewed token", got)
	}
}

func nextLimitRead(t *testing.T, started <-chan string) string {
	t.Helper()
	select {
	case token := <-started:
		return token
	case <-time.After(5 * time.Second):
		t.Fatal("no limit read started")
	}
	return ""
}
