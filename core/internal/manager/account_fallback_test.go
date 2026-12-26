package manager

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

type fakeAccountFallback struct {
	reads        []usage.AccountLimits
	balanced     []string
	notices      []contracts.Notice
	gateways     [][]string
	sessions     []string
	tokenDefault bool
}

func (f *fakeAccountFallback) Balance(_ context.Context, _, planned string) usage.Choice {
	f.balanced = append(f.balanced, planned)
	return usage.ChooseAccount(planned, f.reads)
}

func (f *fakeAccountFallback) TokenConnection(context.Context, string, string) bool {
	return f.tokenDefault
}

func (f *fakeAccountFallback) Notify(_ context.Context, session string, _ state.HomeRef, gateways []string, _ string, _ i18n.Language, notice contracts.Notice) {
	if notice.Code != contracts.CodeAccountFallback && notice.Code != contracts.CodeAccountNoQuota && notice.Code != contracts.CodeAgentVendorDown && notice.Code != contracts.CodeAgentFallbackDown {
		return
	}
	f.sessions = append(f.sessions, session)
	f.gateways = append(f.gateways, gateways)
	f.notices = append(f.notices, notice)
}

func newFallbackHandler(t *testing.T, reads ...usage.AccountLimits) (*Handler, *fakeAccountFallback, *state.State) {
	t.Helper()
	h, _, _, wt, _, st := newTestHandler(t, "forum")
	wt.path = t.TempDir()
	st.Home = state.HomeRef{ID: "home", Type: "forum"}
	h.validateAccount = func(_, _ string) error { return nil }
	fallback := &fakeAccountFallback{reads: reads}
	h.SetAccountFallback(fallback)
	h.SetNoticeRouter(fallback)
	return h, fallback, st
}

func readOf(account string, usedPercent float64) usage.AccountLimits {
	return usage.AccountLimits{
		Vendor:  "banyan",
		Account: account,
		Status:  usage.LimitsReady,
		Limits:  []contracts.Limit{{UsedPercent: usedPercent}},
	}
}

func spentDefaultWork() usage.AccountLimits {
	read := readOf("work", 100)
	read.Default = true
	return read
}

func renderedNotice(t *testing.T, notice contracts.Notice) string {
	t.Helper()
	text, err := contracts.NewRenderer().Render(i18n.English, notice)
	if err != nil {
		t.Fatalf("render %s: %v", notice.Code.Key(), err)
	}
	return text
}

func TestNewSessionStartsOnTheNextAccountWhenTheDefaultOneIsSpent(t *testing.T) {
	h, fallback, st := newFallbackHandler(t, spentDefaultWork(), readOf("perso", 10))

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}

	sess, ok := st.FindSession("fresh")
	if !ok || sess.Account != "perso" {
		t.Fatalf("session account = %q (found %v), want perso", sess.Account, ok)
	}
	if len(fallback.notices) != 1 || fallback.notices[0].Code != contracts.CodeAccountFallback {
		t.Fatalf("notices = %+v, want one account fallback notice", fallback.notices)
	}
	if text := renderedNotice(t, fallback.notices[0]); !strings.Contains(text, "work") || !strings.Contains(text, "perso") {
		t.Fatalf("rendered notice %q does not name both accounts", text)
	}
}

func TestATokenDefaultConnectionKeepsTheSessionOffTheSpentProfile(t *testing.T) {
	h, fallback, st := newFallbackHandler(t, spentDefaultWork(), readOf("perso", 10))
	fallback.tokenDefault = true

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}

	sess, ok := st.FindSession("fresh")
	if !ok || sess.Account != "" {
		t.Fatalf("session account = %q (found %v), want none: the default token connection serves it", sess.Account, ok)
	}
	if len(fallback.balanced) != 0 || len(fallback.notices) != 0 {
		t.Fatalf("balanced %v, notices %+v: the native profiles must not be balanced for a token session", fallback.balanced, fallback.notices)
	}
}

func TestWithoutTheFallbackPortTheAccountIsUntouched(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "forum")
	st.Home = state.HomeRef{ID: "home", Type: "forum"}
	h.validateAccount = func(_, _ string) error { return nil }

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan", "account", "work")); err != nil {
		t.Fatal(err)
	}

	sess, _ := st.FindSession("fresh")
	if sess.Account != "work" {
		t.Fatalf("session account = %q, want work kept when the fallback is off", sess.Account)
	}
}

func TestNoQuotaKeepsThePlannedAccountAndSaysSo(t *testing.T) {
	h, fallback, st := newFallbackHandler(t, spentDefaultWork(), readOf("perso", 100))

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}

	sess, _ := st.FindSession("fresh")
	if sess.Account != "" {
		t.Fatalf("session account = %q, want the planned default kept", sess.Account)
	}
	if len(fallback.notices) != 1 || fallback.notices[0].Code != contracts.CodeAccountNoQuota {
		t.Fatalf("notices = %+v, want one no-quota notice", fallback.notices)
	}
	if text := renderedNotice(t, fallback.notices[0]); !strings.Contains(text, "work") {
		t.Fatalf("rendered notice %q does not name the kept account", text)
	}
}

func TestTheOnlySpentAccountIsAnnouncedToTheHomeGateway(t *testing.T) {
	h, fallback, st := newFallbackHandler(t, spentDefaultWork())

	if _, err := h.sessionCreateRun(localCtx(), args("name", "stuck", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}

	sess, _ := st.FindSession("stuck")
	if sess.Account != "" {
		t.Fatalf("session account = %q, want the only planned account kept", sess.Account)
	}
	if len(fallback.notices) != 1 || fallback.notices[0].Code != contracts.CodeAccountNoQuota {
		t.Fatalf("notices = %+v, want the only spent account announced once as no-quota", fallback.notices)
	}
	if fallback.sessions[0] != "stuck" {
		t.Fatalf("notice session = %q, want the session whose creation spent the account", fallback.sessions[0])
	}
	if text := renderedNotice(t, fallback.notices[0]); !strings.Contains(text, "work") {
		t.Fatalf("rendered notice %q does not name the only spent account", text)
	}
}

func TestUnreadableLimitsKeepThePlannedAccountSilently(t *testing.T) {
	unavailable := usage.AccountLimits{Vendor: "banyan", Account: "work", Default: true, Status: usage.LimitsUnavailable}
	h, fallback, st := newFallbackHandler(t, unavailable, readOf("perso", 10))

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}

	sess, _ := st.FindSession("fresh")
	if sess.Account != "" || len(fallback.notices) != 0 {
		t.Fatalf("account %q, notices %+v: want the planned default kept with no notice", sess.Account, fallback.notices)
	}
}

func TestUnavailableCandidateKeepsThePlannedAccountWithoutANoQuotaNotice(t *testing.T) {
	unavailable := usage.AccountLimits{Vendor: "banyan", Account: "perso", Status: usage.LimitsUnavailable}
	h, fallback, st := newFallbackHandler(t, spentDefaultWork(), unavailable)

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}

	sess, _ := st.FindSession("fresh")
	if sess.Account != "" || len(fallback.notices) != 0 {
		t.Fatalf("account %q, notices %+v: want the planned default kept and no no-quota notice", sess.Account, fallback.notices)
	}
}

func TestAccountWithoutAWindowIsNeverAReplacement(t *testing.T) {
	bare := usage.AccountLimits{Vendor: "banyan", Account: "perso", Status: usage.LimitsReady}
	h, fallback, st := newFallbackHandler(t, spentDefaultWork(), bare)

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}

	sess, _ := st.FindSession("fresh")
	if sess.Account != "" || len(fallback.notices) != 0 {
		t.Fatalf("account %q, notices %+v: want the planned default kept, perso has no proven quota", sess.Account, fallback.notices)
	}
}

func TestScopedWindowAtZeroPercentDoesNotMoveTheAccount(t *testing.T) {
	scopedSpent := usage.AccountLimits{
		Vendor:  "banyan",
		Account: "work",
		Default: true,
		Status:  usage.LimitsReady,
		Limits:  []contracts.Limit{{Scope: "opal", UsedPercent: 100}, {UsedPercent: 20}},
	}
	h, fallback, st := newFallbackHandler(t, scopedSpent, readOf("perso", 10))

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}

	sess, _ := st.FindSession("fresh")
	if sess.Account != "" || len(fallback.notices) != 0 {
		t.Fatalf("account %q, notices %+v: want the planned default kept with no notice", sess.Account, fallback.notices)
	}
}

func TestExplicitAccountIsNeverMovedNorAnnounced(t *testing.T) {
	h, fallback, st := newFallbackHandler(t, readOf("work", 100), readOf("perso", 10))

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan", "account", "work")); err != nil {
		t.Fatal(err)
	}

	sess, _ := st.FindSession("fresh")
	if sess.Account != "work" {
		t.Fatalf("session account = %q, want the explicit work kept", sess.Account)
	}
	if len(fallback.balanced) != 0 || len(fallback.notices) != 0 {
		t.Fatalf("balanced %v, notices %+v: an explicit account is never balanced nor announced", fallback.balanced, fallback.notices)
	}
}

func TestExplicitSpentAccountIsNeverMovedNorAnnounced(t *testing.T) {
	h, fallback, st := newFallbackHandler(t, readOf("work", 100))

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan", "account", "work")); err != nil {
		t.Fatal(err)
	}

	sess, _ := st.FindSession("fresh")
	if sess.Account != "work" || len(fallback.balanced) != 0 || len(fallback.notices) != 0 {
		t.Fatalf("account %q, balanced %v, notices %+v: a spent explicit account is kept silently", sess.Account, fallback.balanced, fallback.notices)
	}
}

func TestAgentAccountIsNeverMovedNorAnnounced(t *testing.T) {
	h, fallback, st := newFallbackHandler(t, spentDefaultWork(), readOf("perso", 10))
	created, err := storeOf(t, h).Create(agent.CreateSpec{Name: "bob", Backend: "banyan"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(created.Home, "account"), []byte("work\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "agent", "bob")); err != nil {
		t.Fatal(err)
	}

	sess, _ := st.FindSession("fresh")
	if sess.Account != "work" || len(fallback.balanced) != 0 || len(fallback.notices) != 0 {
		t.Fatalf("account %q, balanced %v, notices %+v: the account of an agent is a deliberate choice", sess.Account, fallback.balanced, fallback.notices)
	}
}

func TestRemoteHostAccountIsNeverMoved(t *testing.T) {
	h, fallback, st := newFallbackHandler(t, spentDefaultWork(), readOf("perso", 10))
	h.SetHosts(&fakeHosts{name: "box", wt: &fakeWT{path: "/srv/work/fresh-wt", scratchBase: t.TempDir()}, workspace: "/srv/work"})

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan", "host", "box", "project", "app")); err != nil {
		t.Fatal(err)
	}

	sess, _ := st.FindSession("fresh")
	if sess.Account != "" || len(fallback.balanced) != 0 || len(fallback.notices) != 0 {
		t.Fatalf("account %q, balanced %v, notices %+v: a session on a remote host is never balanced", sess.Account, fallback.balanced, fallback.notices)
	}
}

func TestRemoteBackendAccountIsNeverMoved(t *testing.T) {
	h, fallback, st := newFallbackHandler(t, spentDefaultWork(), readOf("perso", 10))
	h.SetRemoteBackend(true)

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}

	sess, _ := st.FindSession("fresh")
	if sess.Account != "" || len(fallback.balanced) != 0 || len(fallback.notices) != 0 {
		t.Fatalf("account %q, balanced %v, notices %+v: a remote backend never balances accounts", sess.Account, fallback.balanced, fallback.notices)
	}
}

func TestRefusedTargetKeepsThePlannedAccount(t *testing.T) {
	h, fallback, st := newFallbackHandler(t, spentDefaultWork(), readOf("perso", 10))
	h.validateAccount = func(_, profile string) error {
		if profile == "perso" {
			return errors.New("no login for perso")
		}
		return nil
	}

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}

	sess, _ := st.FindSession("fresh")
	if sess.Account != "" || len(fallback.notices) != 0 {
		t.Fatalf("account %q, notices %+v: a target failing the account checks is refused and the planned default kept", sess.Account, fallback.notices)
	}
}

func TestLaunchVendorErrorKeepsThePlannedAccount(t *testing.T) {
	h, fallback, st := newFallbackHandler(t, spentDefaultWork(), readOf("perso", 10))
	h.resolveVendor = func(_, _, _ string) (string, error) {
		return "", errors.New("vendor unresolved")
	}

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan")); err != nil {
		t.Fatalf("session create failed on a launch vendor error: %v", err)
	}

	sess, ok := st.FindSession("fresh")
	if !ok || sess.Account != "" || len(fallback.notices) != 0 {
		t.Fatalf("account %q (found %v), notices %+v: want the planned default kept without a notice", sess.Account, ok, fallback.notices)
	}
}

func TestPreflightNeverBalancesAnAccount(t *testing.T) {
	h, fallback, _ := newFallbackHandler(t, spentDefaultWork(), readOf("perso", 10))

	if err := h.PreflightAccount(localCtx(), args("name", "preview", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}

	if len(fallback.balanced) != 0 {
		t.Fatalf("preflight balanced accounts %v, want none", fallback.balanced)
	}
}

func TestResumedThenSwitchedSessionKeepsItsAccount(t *testing.T) {
	h, fallback, st := newFallbackHandler(t, spentDefaultWork(), readOf("perso", 10))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "running", Account: "work", Archived: true, ResumeToken: "resume-me"}, nil); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionResumeRun(localCtx(), args("name", "running")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionSwitchRun(localCtx(), args("name", "running", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}

	running, ok := st.FindSession("running")
	if !ok || running.Account != "work" {
		t.Fatalf("running session account = %q (found %v), want work untouched by resume and switch", running.Account, ok)
	}
	if len(fallback.balanced) != 0 {
		t.Fatalf("resume and switch balanced accounts %v, want none", fallback.balanced)
	}
}

func TestTheAccountNoticeOfAnAdoptedSessionNamesItsGateway(t *testing.T) {
	h, fallback, _ := newFallbackHandler(t, spentDefaultWork(), readOf("perso", 10))

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "tg-42", "vendor", "banyan", "channel-id", "42", "gateways", "wireless", "shared", "true")); err != nil {
		t.Fatal(err)
	}

	if len(fallback.gateways) != 2 || fallback.gateways[0] != nil || !slices.Equal(fallback.gateways[1], []string{"wireless"}) {
		t.Fatalf("notice gateways = %q, want the home for the first and wireless for the adopted one", fallback.gateways)
	}
}
