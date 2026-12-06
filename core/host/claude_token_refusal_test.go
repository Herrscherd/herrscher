package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/usage"
)

type fakeTokenReader struct {
	limits []contracts.Limit
	err    error
	calls  int
	token  string
}

func (f *fakeTokenReader) read(_ context.Context, access contracts.ProbeAccess) ([]contracts.Limit, error) {
	f.calls++
	f.token = access.Getenv(claudeOAuthTokenEnv)
	return f.limits, f.err
}

func claudePlugin(reader contracts.LimitReader) contracts.Plugin {
	return contracts.Plugin{Manifest: contracts.Manifest{Kind: contracts.VendorClaude}, Limits: reader}
}

func tokenRefusal(t *testing.T, fx tokenFixture, req BackendRequest, plugin contracts.Plugin) error {
	t.Helper()
	req.VaultDir = fx.tokens.dir
	return req.claudeTokenRefusal(t.Context(), newHostMessages(), plugin)
}

func TestExpiredTokenRefusesTheSessionWithItsRemedy(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	reader := &fakeTokenReader{err: usage.ErrAccountExpired}
	err := tokenRefusal(t, fx, BackendRequest{Connection: "claude:work"}, claudePlugin(reader.read))
	if !errors.Is(err, usage.ErrAccountExpired) {
		t.Fatalf("err = %v, want the expired refusal", err)
	}
	if reader.token != claudeTokenSentinel {
		t.Fatalf("the limit read ran with token %q, want the stored token", reader.token)
	}
	text := err.Error()
	if !strings.Contains(text, "claude:work") || !strings.Contains(text, "herrscher connection remove claude:work") {
		t.Fatalf("err = %q, want the connection and its remedy on the same line", text)
	}
	if strings.Contains(text, claudeTokenSentinel) {
		t.Fatalf("err = %q, must not carry the token", text)
	}
}

func TestExhaustedTokenRefusesTheSessionWithItsRemedy(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	reader := &fakeTokenReader{limits: []contracts.Limit{{UsedPercent: 100}}}
	err := tokenRefusal(t, fx, BackendRequest{Connection: "claude:work"}, claudePlugin(reader.read))
	if !errors.Is(err, manager.ErrAccountSpent) {
		t.Fatalf("err = %v, want the exhausted refusal", err)
	}
	if text := err.Error(); !strings.Contains(text, "claude:work") || !strings.Contains(text, "herrscher connection default") {
		t.Fatalf("err = %q, want the connection and the default remedy on the same line", text)
	}
}

func TestTokenWithQuotaStartsTheSession(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	reader := &fakeTokenReader{limits: []contracts.Limit{{UsedPercent: 20}}}
	if err := tokenRefusal(t, fx, BackendRequest{Connection: "claude:work"}, claudePlugin(reader.read)); err != nil {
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
	reader := &fakeTokenReader{err: contracts.ErrLimitsUnavailable}
	if err := tokenRefusal(t, fx, BackendRequest{Connection: "claude:work"}, claudePlugin(reader.read)); err != nil {
		t.Fatalf("err = %v, want unavailable limits to start the session", err)
	}
}

func TestNoStoredTokenSkipsTheLimitRead(t *testing.T) {
	fx := isolateTokenTest(t)
	reader := &fakeTokenReader{err: usage.ErrAccountExpired}
	if err := tokenRefusal(t, fx, BackendRequest{Connection: "claude:work"}, claudePlugin(reader.read)); err != nil {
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
	reader := &fakeTokenReader{err: usage.ErrAccountExpired}
	if err := tokenRefusal(t, fx, BackendRequest{Connection: "claude:work", Account: "perso"}, claudePlugin(reader.read)); err != nil {
		t.Fatalf("err = %v, want an explicit profile to bypass the token check", err)
	}
	if reader.calls != 0 {
		t.Fatalf("limit reads = %d, want none for an explicit profile", reader.calls)
	}
}

func TestOtherVendorsSkipTheTokenRefusal(t *testing.T) {
	fx := isolateTokenTest(t)
	reader := &fakeTokenReader{err: usage.ErrAccountExpired}
	plugin := contracts.Plugin{Manifest: contracts.Manifest{Kind: contracts.VendorCodex}, Limits: reader.read}
	if err := tokenRefusal(t, fx, BackendRequest{Connection: "codex:work"}, plugin); err != nil {
		t.Fatalf("err = %v, want no token check for codex", err)
	}
	if reader.calls != 0 {
		t.Fatalf("limit reads = %d, want none", reader.calls)
	}
}
