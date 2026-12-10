package host

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/declaration"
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
	f.seen = access.Getenv(claudeOAuthEnv)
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

func claudePlugin(reader contracts.LimitReader) contracts.Plugin {
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: declaration.Claude},
		Limits:   reader,
		Backend: func(context.Context, contracts.PluginConfig) (contracts.Backend, error) {
			return nil, errBackendStarted
		},
	}
}

func tokenRefusal(t *testing.T, req BackendRequest, plugin contracts.Plugin) error {
	t.Helper()
	if req.Limits == nil {
		req.Limits = newLimitsCache()
	}
	return req.claudeTokenRefusal(t.Context(), newHostMessages(), plugin)
}

func exhaustedLimits() []contracts.Limit {
	return []contracts.Limit{{UsedPercent: 100}}
}

func TestExhaustedTokenRefusesTheSessionWithItsRemedy(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	reader := &fakeTokenReader{limits: exhaustedLimits()}
	err := tokenRefusal(t, BackendRequest{Connection: "claude:work"}, claudePlugin(reader.read))
	if !errors.Is(err, errClaudeTokenExhausted) {
		t.Fatalf("err = %v, want the exhausted refusal", err)
	}
	if reader.seen != claudeTokenSentinel {
		t.Fatalf("the limit read ran with token %q, want the stored token", reader.seen)
	}
	text := err.Error()
	if !strings.Contains(text, "claude:work") || !strings.Contains(text, "herrscher connection default") {
		t.Fatalf("err = %q, want the connection and the default remedy on the same line", text)
	}
	if strings.Contains(text, claudeTokenSentinel) {
		t.Fatalf("err = %q, must not carry the token", text)
	}
}

func TestTokenWithQuotaStartsTheSession(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	reader := &fakeTokenReader{limits: []contracts.Limit{{UsedPercent: 20}}}
	if err := tokenRefusal(t, BackendRequest{Connection: "claude:work"}, claudePlugin(reader.read)); err != nil {
		t.Fatalf("err = %v, want the session to start", err)
	}
	if reader.calls != 1 {
		t.Fatalf("limit reads = %d, want the token read once", reader.calls)
	}
}

func TestUnreadableTokenLimitsDoNotRefuse(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	failing := func(context.Context, contracts.ProbeAccess) (contracts.LimitReport, error) {
		return contracts.LimitReport{}, contracts.ErrLimitsUnavailable
	}
	if err := tokenRefusal(t, BackendRequest{Connection: "claude:work"}, claudePlugin(failing)); err != nil {
		t.Fatalf("err = %v, want unavailable limits to start the session", err)
	}
}

func TestTokenLimitReadNeverSeesTheDaemonEnvironment(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(claudeOAuthEnv, "daemon-own-token")
	reader := &fakeTokenReader{limits: exhaustedLimits()}
	err := tokenRefusal(t, BackendRequest{Connection: "claude:work"}, claudePlugin(reader.read))
	if !errors.Is(err, errClaudeTokenExhausted) {
		t.Fatalf("err = %v, want the stored token refused, not the daemon token", err)
	}
	if reader.seen != claudeTokenSentinel {
		t.Fatalf("the limit read saw %q, want the stored token only", reader.seen)
	}
}

func TestNoStoredTokenSkipsTheLimitRead(t *testing.T) {
	isolateTokenTest(t)
	reader := &fakeTokenReader{limits: exhaustedLimits()}
	if err := tokenRefusal(t, BackendRequest{Connection: "claude:work"}, claudePlugin(reader.read)); err != nil {
		t.Fatalf("err = %v, want no refusal without a stored token", err)
	}
	if reader.calls != 0 {
		t.Fatalf("limit reads = %d, want none", reader.calls)
	}
}

func TestExplicitAccountSkipsTheTokenRefusal(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	reader := &fakeTokenReader{limits: exhaustedLimits()}
	if err := tokenRefusal(t, BackendRequest{Connection: "claude:work", Account: "perso"}, claudePlugin(reader.read)); err != nil {
		t.Fatalf("err = %v, want an explicit profile to bypass the token check", err)
	}
	if reader.calls != 0 {
		t.Fatalf("limit reads = %d, want none for an explicit profile", reader.calls)
	}
}

func TestOtherVendorsSkipTheTokenRefusal(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	reader := &fakeTokenReader{limits: exhaustedLimits()}
	plugin := contracts.Plugin{Manifest: contracts.Manifest{Kind: declaration.Codex}, Limits: reader.read}
	if err := tokenRefusal(t, BackendRequest{Connection: "codex:work"}, plugin); err != nil {
		t.Fatalf("err = %v, want no token check for codex", err)
	}
	if reader.calls != 0 {
		t.Fatalf("limit reads = %d, want none", reader.calls)
	}
}

func TestBuildBackendRefusesAnExhaustedTokenConnectionBeforeStarting(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	reader := &fakeTokenReader{limits: exhaustedLimits()}
	req := BackendRequest{
		Vendor:     declaration.Claude,
		Connection: "claude:work",
		Plugins:    []contracts.Plugin{claudePlugin(reader.read)},
		Limits:     &usage.LimitsCache{Now: time.Now, Timeout: time.Second},
	}
	_, _, err := buildBackend(t.Context(), newHostMessages(), req)
	if !errors.Is(err, errClaudeTokenExhausted) {
		t.Fatalf("err = %v, want the exhausted refusal before the backend starts", err)
	}
	if errors.Is(err, errBackendStarted) {
		t.Fatal("the backend started although the token is exhausted")
	}
}

func TestBuildBackendStartsAToken(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	reader := &fakeTokenReader{limits: []contracts.Limit{{UsedPercent: 20}}}
	req := BackendRequest{
		Vendor:     declaration.Claude,
		Connection: "claude:work",
		Plugins:    []contracts.Plugin{claudePlugin(reader.read)},
		Limits:     &usage.LimitsCache{Now: time.Now, Timeout: time.Second},
	}
	_, _, err := buildBackend(t.Context(), newHostMessages(), req)
	if !errors.Is(err, errBackendStarted) {
		t.Fatalf("err = %v, want the backend to start with quota left", err)
	}
}

func TestExpiredTokenRefusesTheSessionWithItsRemedy(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	reader := &fakeTokenReader{err: refusedByVendor()}
	err := tokenRefusal(t, BackendRequest{Connection: "claude:work"}, claudePlugin(reader.read))
	if !errors.Is(err, errClaudeTokenRefused) {
		t.Fatalf("err = %v, want the refused token", err)
	}
	text := err.Error()
	for _, want := range []string{"claude:work", "claude setup-token", "herrscher connection add claude:work --token"} {
		if !strings.Contains(text, want) {
			t.Fatalf("err = %q, want %q in the remedy", text, want)
		}
	}
	if strings.Contains(text, claudeTokenSentinel) {
		t.Fatalf("err = %q, must not carry the token", text)
	}
}

func TestRefusedTokenDoesNotStartTheBackend(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	reader := &fakeTokenReader{err: refusedByVendor()}
	req := BackendRequest{
		Vendor:     declaration.Claude,
		Connection: "claude:work",
		Plugins:    []contracts.Plugin{claudePlugin(reader.read)},
		Limits:     &usage.LimitsCache{Now: time.Now, Timeout: time.Second},
	}
	_, _, err := buildBackend(t.Context(), newHostMessages(), req)
	if !errors.Is(err, errClaudeTokenRefused) {
		t.Fatalf("err = %v, want the refused token before the backend starts", err)
	}
	if errors.Is(err, errBackendStarted) {
		t.Fatal("the backend started with a refused token")
	}
}

func TestRefusedTokenIsReadAgainOnceReplaced(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	reader := &fakeTokenReader{err: refusedByVendor()}
	req := BackendRequest{Connection: "claude:work", Limits: &usage.LimitsCache{Now: time.Now, Timeout: time.Second}}
	plugin := claudePlugin(reader.read)
	if err := req.claudeTokenRefusal(t.Context(), newHostMessages(), plugin); !errors.Is(err, errClaudeTokenRefused) {
		t.Fatalf("err = %v, want the refused token", err)
	}

	const renewed = "herrscher-sentinel-claude-oauth-renewed"
	if err := fx.tokens.store(t.Context(), "claude:work", renewed); err != nil {
		t.Fatal(err)
	}
	reader.err = nil
	reader.limits = []contracts.Limit{{UsedPercent: 20}}
	if err := req.claudeTokenRefusal(t.Context(), newHostMessages(), plugin); err != nil {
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
			if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
				t.Fatal(err)
			}
			reader := &fakeTokenReader{err: failure}
			if err := tokenRefusal(t, BackendRequest{Connection: "claude:work"}, claudePlugin(reader.read)); err != nil {
				t.Fatalf("err = %v, want the session to start", err)
			}
		})
	}
}

func TestSlowReadWithTheOldTokenDoesNotRefuseTheRenewedOne(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	const renewed = "herrscher-sentinel-claude-oauth-renewed"
	release := make(chan struct{})
	defer close(release)
	started := make(chan string, 4)
	reader := func(ctx context.Context, access contracts.ProbeAccess) (contracts.LimitReport, error) {
		token := access.Getenv(claudeOAuthEnv)
		started <- token
		if token == claudeTokenSentinel {
			select {
			case <-release:
			case <-ctx.Done():
			}
			return contracts.LimitReport{}, refusedByVendor()
		}
		return contracts.LimitReport{Limits: []contracts.Limit{{UsedPercent: 20}}}, nil
	}
	req := BackendRequest{Connection: "claude:work", Limits: &usage.LimitsCache{Now: time.Now, Timeout: time.Minute}}
	plugin := claudePlugin(reader)

	slow := make(chan error, 1)
	go func() { slow <- req.claudeTokenRefusal(t.Context(), newHostMessages(), plugin) }()
	if got := nextLimitRead(t, started); got != claudeTokenSentinel {
		t.Fatalf("the first read ran with %q, want the old token", got)
	}

	if err := fx.tokens.store(t.Context(), "claude:work", renewed); err != nil {
		t.Fatal(err)
	}
	fresh := make(chan error, 1)
	go func() { fresh <- req.claudeTokenRefusal(t.Context(), newHostMessages(), plugin) }()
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
