package host

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/usage"
)

var errBackendStarted = errors.New("backend started")

type fakeTokenReader struct {
	limits []contracts.Limit
	calls  int
	seen   string
}

func (f *fakeTokenReader) read(_ context.Context, access contracts.ProbeAccess) ([]contracts.Limit, error) {
	f.calls++
	f.seen = access.Getenv(claudeOAuthEnv)
	if f.seen == "" {
		return nil, contracts.ErrLimitsUnavailable
	}
	return f.limits, nil
}

func claudePlugin(reader contracts.LimitReader) contracts.Plugin {
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: contracts.VendorClaude},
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
	failing := func(context.Context, contracts.ProbeAccess) ([]contracts.Limit, error) {
		return nil, contracts.ErrLimitsUnavailable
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
	plugin := contracts.Plugin{Manifest: contracts.Manifest{Kind: contracts.VendorCodex}, Limits: reader.read}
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
		Vendor:     contracts.VendorClaude,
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
		Vendor:     contracts.VendorClaude,
		Connection: "claude:work",
		Plugins:    []contracts.Plugin{claudePlugin(reader.read)},
		Limits:     &usage.LimitsCache{Now: time.Now, Timeout: time.Second},
	}
	_, _, err := buildBackend(t.Context(), newHostMessages(), req)
	if !errors.Is(err, errBackendStarted) {
		t.Fatalf("err = %v, want the backend to start with quota left", err)
	}
}
