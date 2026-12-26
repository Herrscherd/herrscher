package manager

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/launchtest"
)

type launchNotices struct {
	notices  []contracts.Notice
	gateways [][]string
	sessions []string
}

func (l *launchNotices) Notify(_ context.Context, session string, _ home.Ref, gateways []string, _ string, _ i18n.Language, notice contracts.Notice) {
	ofTheLaunch := []contracts.Code{
		contracts.CodeAccountFallback, contracts.CodeAccountNoQuota,
		contracts.CodeAgentVendorDown, contracts.CodeAgentFallbackDown,
	}
	if !slices.Contains(ofTheLaunch, notice.Code) {
		return
	}
	l.sessions = append(l.sessions, session)
	l.gateways = append(l.gateways, gateways)
	l.notices = append(l.notices, notice)
}

func forumHandler(t *testing.T) (*Handler, *launchNotices, *state.State) {
	t.Helper()
	h, _, _, wt, _, st := newTestHandler(t, "forum")
	wt.path = t.TempDir()
	st.Home = home.Ref{ID: "home", Type: "forum"}
	announced := &launchNotices{}
	h.SetNoticeRouter(announced)
	return h, announced, st
}

func renderedNotice(t *testing.T, notice contracts.Notice) string {
	t.Helper()
	text, err := contracts.NewRenderer().Render(i18n.English, notice)
	if err != nil {
		t.Fatalf("render %s: %v", notice.Code.Key(), err)
	}
	return text
}

func createdSession(t *testing.T, h *Handler, st *state.State, input contracts.Input) state.Session {
	t.Helper()
	if _, err := h.sessionCreateRun(localCtx(), input); err != nil {
		t.Fatal(err)
	}
	sess, ok := st.FindSession(input.Get("name"))
	if !ok {
		t.Fatalf("session %q is not recorded", input.Get("name"))
	}
	return sess
}

func requireTheOnlyNotice(t *testing.T, announced *launchNotices, code contracts.Code, named ...string) {
	t.Helper()
	if len(announced.notices) != 1 || announced.notices[0].Code != code {
		t.Fatalf("notices = %+v, want one %s", announced.notices, code.Key())
	}
	text := renderedNotice(t, announced.notices[0])
	for _, name := range named {
		if !strings.Contains(text, name) {
			t.Fatalf("notice %q does not name %q", text, name)
		}
	}
}

type refusedLaunch struct {
	name    string
	refuse  func(world *launchtest.World)
	asked   []string
	refusal string
}

func TestARefusedLaunchCreatesNothing(t *testing.T) {
	for _, tc := range []refusedLaunch{
		{
			name:    "disabled backend",
			refuse:  func(world *launchtest.World) { world.Disabled = []string{"cedar"} },
			asked:   []string{"vendor", "cedar"},
			refusal: `backend "cedar" is disabled`,
		},
		{
			name:    "unreadable configuration",
			refuse:  func(world *launchtest.World) { world.ConfigErr = errors.New("broken config") },
			asked:   []string{"vendor", "banyan"},
			refusal: "broken config",
		},
		{
			name:    "effort the model does not offer",
			refuse:  func(world *launchtest.World) { world.EffortErr = errors.New("no such effort") },
			asked:   []string{"effort", "extreme"},
			refusal: "no such effort",
		},
		{
			name:    "explicit command under the catalogue policy",
			refuse:  func(world *launchtest.World) { world.CatalogueOnly = true },
			asked:   []string{"cmd", "banyan --model x", "model", "gw-banyan-opal-5"},
			refusal: launch.ErrExplicitCmdRefused.Error(),
		},
		{
			name:    "no model under the catalogue policy",
			refuse:  func(world *launchtest.World) { world.CatalogueOnly = true },
			refusal: launch.ErrModelRequired.Error(),
		},
		{
			name: "refused account",
			refuse: func(world *launchtest.World) {
				world.CheckAccount = func(context.Context, launchtest.Account) error { return errors.New("no such profile") }
			},
			asked:   []string{"vendor", "banyan", "account", "ghost"},
			refusal: "no such profile",
		},
		{
			name: "refused connection",
			refuse: func(world *launchtest.World) {
				world.CheckConnection = func(string, string) error { return errors.New("not a key") }
			},
			asked:   []string{"vendor", "banyan", "connection", "banyan:sub-1"},
			refusal: "not a key",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _, sup, wt, _, st := newTestHandler(t, "category")
			if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
				t.Fatal(err)
			}
			tc.refuse(launchWorld(h))
			_, err := h.sessionCreateRun(localCtx(), args(append([]string{"name", "demo"}, tc.asked...)...))
			if err == nil || !strings.Contains(err.Error(), tc.refusal) {
				t.Fatalf("create = %v, want a refusal saying %q", err, tc.refusal)
			}
			if _, recorded := st.FindSession("demo"); recorded || len(sup.started) != 0 || len(wt.created) != 0 {
				t.Fatalf("the refused create recorded %v, started %v and prepared %v", recorded, sup.started, wt.created)
			}
		})
	}
}

func TestARefusedSwitchLeavesTheSessionAsItWas(t *testing.T) {
	for _, tc := range []refusedLaunch{
		{
			name:    "disabled backend",
			refuse:  func(world *launchtest.World) { world.Disabled = []string{"cedar"} },
			asked:   []string{"vendor", "cedar"},
			refusal: `backend "cedar" is disabled`,
		},
		{
			name: "disabled backend reached by its command",
			refuse: func(world *launchtest.World) {
				world.Commands = map[string]string{"cedar": "cedar"}
				world.Disabled = []string{"cedar"}
			},
			asked:   []string{"vendor", "", "cmd", "cedar"},
			refusal: `backend "cedar" is disabled`,
		},
		{
			name:    "unreadable configuration",
			refuse:  func(world *launchtest.World) { world.ConfigErr = errors.New("broken config") },
			asked:   []string{"vendor", "cedar"},
			refusal: "broken config",
		},
		{
			name:    "explicit command under the catalogue policy",
			refuse:  func(world *launchtest.World) { world.CatalogueOnly = true },
			asked:   []string{"vendor", "cedar", "cmd", "cedar --model x"},
			refusal: launch.ErrExplicitCmdRefused.Error(),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _, sup, _, _, st := newTestHandler(t, "category")
			before := state.Session{Person: authz.LocalPersonID, Name: "alpha", Vendor: "banyan", Cmd: "banyan", ModelID: "gw-banyan-opal-5", ResumeToken: "tok"}
			if err := st.AddSessionInSlot(before, nil); err != nil {
				t.Fatal(err)
			}
			tc.refuse(launchWorld(h))
			_, err := h.sessionSwitchRun(localCtx(), args(append([]string{"name", "alpha", "handoff", "none"}, tc.asked...)...))
			if err == nil || !strings.Contains(err.Error(), tc.refusal) {
				t.Fatalf("switch = %v, want a refusal saying %q", err, tc.refusal)
			}
			requireTheRuntimeOf(t, st, before)
			if len(sup.restarted) != 0 || len(sup.started) != 0 || len(sup.stopped) != 0 {
				t.Fatalf("the refused switch restarted %v, started %v, stopped %v", sup.restarted, sup.started, sup.stopped)
			}
		})
	}
}

func requireTheRuntimeOf(t *testing.T, st *state.State, want state.Session) {
	t.Helper()
	got, _ := st.FindSession(want.Name)
	if got.Vendor != want.Vendor || got.Cmd != want.Cmd || got.ModelID != want.ModelID || got.ResumeToken != want.ResumeToken {
		t.Fatalf("session %s is left at %+v, want %+v", want.Name, got, want)
	}
}

func TestSwitchingWithoutACommandIsAllowedUnderTheCataloguePolicy(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Vendor: "banyan", Cmd: "banyan", ModelID: "gw-banyan-opal-5"}, nil); err != nil {
		t.Fatal(err)
	}
	world := launchWorld(h)
	world.CatalogueOnly = true
	if _, err := h.sessionSwitchRun(localCtx(), args("name", "alpha", "vendor", "cedar", "model", "gw-cedar-1", "handoff", "none")); err != nil {
		t.Fatal(err)
	}
	if sess, _ := st.FindSession("alpha"); sess.Vendor != "cedar" || sess.ModelID != "gw-cedar-1" {
		t.Fatalf("session = %+v, want cedar on gw-cedar-1", sess)
	}
}

func TestASessionRecordsTheRuntimeItWasGiven(t *testing.T) {
	h, _, st := forumHandler(t)
	launchWorld(h).DaemonModel = "gw-banyan-opal-5"
	byDefault := createdSession(t, h, st, args("name", "fresh", "vendor", "banyan", "effort", "high"))
	if byDefault.ModelID != "gw-banyan-opal-5" || byDefault.Vendor != "banyan" || byDefault.Cmd != "banyan --effort high" {
		t.Fatalf("session = %+v, want the default model and the effort in the command", byDefault)
	}
	asked := createdSession(t, h, st, args("name", "chosen", "vendor", "banyan", "model", "gw-banyan-oak-1"))
	if asked.ModelID != "gw-banyan-oak-1" || asked.Cmd != "banyan" {
		t.Fatalf("session = %+v, want the model it asked for and the bare command", asked)
	}
}

func TestASessionStartsOnTheAccountThatStillHasQuota(t *testing.T) {
	h, announced, st := forumHandler(t)
	launchWorld(h).Balances = map[string]launch.Balance{"banyan": {Outcome: launch.Switched, From: "work", To: "perso"}}
	if sess := createdSession(t, h, st, args("name", "fresh", "vendor", "banyan")); sess.Account != "perso" {
		t.Fatalf("session account = %q, want perso", sess.Account)
	}
	requireTheOnlyNotice(t, announced, contracts.CodeAccountFallback, "work", "perso")
}

func TestASessionWithoutAnyQuotaLeftKeepsItsAccountAndSaysSo(t *testing.T) {
	h, announced, st := forumHandler(t)
	launchWorld(h).Balances = map[string]launch.Balance{"banyan": {Outcome: launch.Exhausted, From: "work"}}
	if sess := createdSession(t, h, st, args("name", "stuck", "vendor", "banyan")); sess.Account != "" {
		t.Fatalf("session account = %q, want the default one kept", sess.Account)
	}
	requireTheOnlyNotice(t, announced, contracts.CodeAccountNoQuota, "work")
	if announced.sessions[0] != "stuck" {
		t.Fatalf("notice of session %q, want stuck", announced.sessions[0])
	}
}

func agentWithAFallbackVendor(t *testing.T, h *Handler) *launchtest.World {
	t.Helper()
	createBanyanRin(t, h)
	if err := storeOf(t, h).SetFallbackModel("rin", "cedar", "gw-cedar-1"); err != nil {
		t.Fatal(err)
	}
	return launchWorld(h)
}

func TestASessionMovesToTheFallbackModelOfItsAgent(t *testing.T) {
	for _, tc := range []struct {
		name  string
		upset func(world *launchtest.World)
		code  contracts.Code
	}{
		{
			name: "no quota left",
			upset: func(world *launchtest.World) {
				world.Balances = map[string]launch.Balance{"banyan": {Outcome: launch.Exhausted, From: "work"}}
			},
			code: contracts.CodeAccountNoQuota,
		},
		{
			name:  "vendor down",
			upset: func(world *launchtest.World) { world.Down = []string{"banyan"} },
			code:  contracts.CodeAgentVendorDown,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, announced, st := forumHandler(t)
			tc.upset(agentWithAFallbackVendor(t, h))
			if sess := createdSession(t, h, st, args("name", "fresh", "agent", "rin")); sess.Vendor != "cedar" || sess.ModelID != "gw-cedar-1" {
				t.Fatalf("session vendor %q model %q, want cedar and gw-cedar-1", sess.Vendor, sess.ModelID)
			}
			requireTheOnlyNotice(t, announced, tc.code)
		})
	}
}

func TestASessionOnAnotherHostIgnoresTheOutageAndTheQuotaSeenHere(t *testing.T) {
	h, announced, st := forumHandler(t)
	world := agentWithAFallbackVendor(t, h)
	world.Down = []string{"banyan"}
	world.Balances = map[string]launch.Balance{"banyan": {Outcome: launch.Switched, From: "work", To: "perso"}}
	h.SetHosts(&fakeHosts{name: "box", wt: &fakeWT{path: "/srv/work/fresh-wt", scratchBase: t.TempDir()}, workspace: "/srv/work"})
	sess := createdSession(t, h, st, args("name", "fresh", "agent", "rin", "host", "box", "project", "app"))
	if sess.Vendor != "banyan" || sess.ModelID == "gw-cedar-1" || sess.Account != "" {
		t.Fatalf("session = %+v, want the agent as it is on another host", sess)
	}
	if len(world.Balanced) != 0 || len(announced.notices) != 0 {
		t.Fatalf("balanced %q, notices %+v, want neither on another host", world.Balanced, announced.notices)
	}
}

func TestAnAccountIsCheckedOnTheHostOfTheSession(t *testing.T) {
	h, _, st := forumHandler(t)
	world := launchWorld(h)
	h.SetHosts(&fakeHosts{name: "box", wt: &fakeWT{path: "/srv/work/fresh-wt", scratchBase: t.TempDir()}, workspace: "/srv/work"})
	sess := createdSession(t, h, st, args("name", "fresh", "vendor", "banyan", "account", "perso", "host", "box", "project", "app"))
	if want := []launchtest.Account{{Host: "box", Vendor: "banyan", Name: "perso"}}; sess.Account != "perso" || !slices.Equal(world.Accounts, want) {
		t.Fatalf("account %q, checks %+v, want perso checked as %+v", sess.Account, world.Accounts, want)
	}
}

func TestCreatingOnAHostWithoutAnyHostRegisteredIsRefused(t *testing.T) {
	h, _, st := forumHandler(t)
	_, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan", "host", "box", "project", "app"))
	if !errors.Is(err, ErrNoHostRegistered) {
		t.Fatalf("create = %v, want ErrNoHostRegistered", err)
	}
	if _, recorded := st.FindSession("fresh"); recorded {
		t.Fatal("the refused create recorded a session")
	}
}

func TestAChosenAccountIsNeverMovedNorAnnounced(t *testing.T) {
	for _, tc := range []struct {
		name    string
		prepare func(t *testing.T, store *agent.Store)
		asked   []string
		account string
	}{
		{name: "asked for", asked: []string{"vendor", "banyan", "account", "work"}, account: "work"},
		{
			name:    "account of the agent",
			prepare: func(t *testing.T, store *agent.Store) { t.Helper(); must(t, store.SetAccount("rin", "work")) },
			asked:   []string{"agent", "rin"},
			account: "work",
		},
		{
			name: "account of the default agent",
			prepare: func(t *testing.T, store *agent.Store) {
				t.Helper()
				must(t, store.SetAccount("rin", "work"))
				must(t, store.SetDefault("rin"))
			},
			asked:   []string{"vendor", "banyan"},
			account: "work",
		},
		{
			name: "agent that keeps its account",
			prepare: func(t *testing.T, store *agent.Store) {
				t.Helper()
				must(t, store.SetAccountFallback("rin", agent.SwitchOff))
			},
			asked: []string{"agent", "rin"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, announced, st := forumHandler(t)
			world := launchWorld(h)
			world.Balances = map[string]launch.Balance{"banyan": {Outcome: launch.Switched, From: "work", To: "perso"}}
			createBanyanRin(t, h)
			if tc.prepare != nil {
				tc.prepare(t, storeOf(t, h))
			}
			sess := createdSession(t, h, st, args(append([]string{"name", "fresh"}, tc.asked...)...))
			if sess.Account != tc.account {
				t.Fatalf("session account = %q, want %q", sess.Account, tc.account)
			}
			if len(world.Balanced) != 0 || len(announced.notices) != 0 {
				t.Fatalf("balanced %q, notices %+v, want neither", world.Balanced, announced.notices)
			}
		})
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestPreflightNeverBalancesAnAccount(t *testing.T) {
	h, _, _ := forumHandler(t)
	world := launchWorld(h)
	if err := h.PreflightAccount(localCtx(), args("name", "preview", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}
	if len(world.Balanced) != 0 {
		t.Fatalf("preflight balanced %q, want nothing", world.Balanced)
	}
}

func TestResumedThenSwitchedSessionKeepsItsAccount(t *testing.T) {
	h, _, st := forumHandler(t)
	world := launchWorld(h)
	world.Balances = map[string]launch.Balance{"banyan": {Outcome: launch.Switched, From: "work", To: "perso"}}
	must(t, st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "running", Account: "work", Archived: true, ResumeToken: "resume-me"}, nil))
	if _, err := h.sessionResumeRun(localCtx(), args("name", "running")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionSwitchRun(localCtx(), args("name", "running", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}
	if running, ok := st.FindSession("running"); !ok || running.Account != "work" {
		t.Fatalf("session account = %q (found %v), want work", running.Account, ok)
	}
	if len(world.Balanced) != 0 {
		t.Fatalf("resume and switch balanced %q, want nothing", world.Balanced)
	}
}

func TestTheAccountNoticeOfAnAdoptedSessionNamesItsGateway(t *testing.T) {
	h, announced, st := forumHandler(t)
	launchWorld(h).Balances = map[string]launch.Balance{"banyan": {Outcome: launch.Switched, From: "work", To: "perso"}}
	createdSession(t, h, st, args("name", "fresh", "vendor", "banyan"))
	createdSession(t, h, st, args("name", "tg-42", "vendor", "banyan", "channel-id", "42", "gateways", "wireless", "shared", "true"))
	if len(announced.gateways) != 2 || announced.gateways[0] != nil || !slices.Equal(announced.gateways[1], []string{"wireless"}) {
		t.Fatalf("notice gateways = %q, want the home for the first and wireless for the adopted one", announced.gateways)
	}
}

func TestNewSessionRecordKeepsTheChosenConnection(t *testing.T) {
	sess := newSessionRecord(createRequest{name: "revue", connection: "banyan:key-1"}, workspace{}, "", "", "")
	if sess.Connection != "banyan:key-1" {
		t.Fatalf("session connection = %q, want banyan:key-1", sess.Connection)
	}
}
