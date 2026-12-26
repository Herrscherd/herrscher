package manager

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type fakeHosts struct {
	name         string
	wt           *fakeWT
	workspace    string
	notReady     error
	materialized []string
	ensured      []string
	mcpWritten   []string
	mcpServers   []int
	mcpAttempts  int
	mcpFailOnce  error
	accountErr   error
	accountSeen  []string
}

func (f *fakeHosts) CheckAccount(_ context.Context, name, vendor, profile string) error {
	if err := f.check(name); err != nil {
		return err
	}
	f.accountSeen = append(f.accountSeen, name+"/"+vendor+"/"+profile)
	return f.accountErr
}

func (f *fakeHosts) Ready(_ context.Context, name string) (*state.HostSlot, error) {
	if err := f.check(name); err != nil {
		return nil, err
	}
	return nil, f.notReady
}

func (f *fakeHosts) ReadyForSession(ctx context.Context, name, _, _ string) (*state.HostSlot, error) {
	return f.Ready(ctx, name)
}

func (f *fakeHosts) check(name string) error {
	if name != f.name {
		return errors.New("unknown host " + name)
	}
	return nil
}

func (f *fakeHosts) Worktrees(name string) (Worktrees, error) {
	if err := f.check(name); err != nil {
		return nil, err
	}
	return f.wt, nil
}

func (f *fakeHosts) Workspace(name string) (string, error) {
	if err := f.check(name); err != nil {
		return "", err
	}
	return f.workspace, nil
}

func (f *fakeHosts) MaterializeMCP(_ context.Context, name, _ string, selection agent.MCPSelection, worktreePath string) error {
	if err := f.check(name); err != nil {
		return err
	}
	f.mcpAttempts++
	if f.mcpFailOnce != nil {
		err := f.mcpFailOnce
		f.mcpFailOnce = nil
		return err
	}
	f.mcpWritten = append(f.mcpWritten, worktreePath)
	f.mcpServers = append(f.mcpServers, len(selection.Servers))
	return nil
}

func (f *fakeHosts) Materialize(_ context.Context, name string, _ agent.Agent, worktreePath string) error {
	if err := f.check(name); err != nil {
		return err
	}
	f.materialized = append(f.materialized, worktreePath)
	return nil
}

func (f *fakeHosts) CheckProject(name, _ string) error {
	return f.check(name)
}

func (f *fakeHosts) EnsureProject(_ context.Context, name, project, _ string) error {
	if name == "" || project == "" {
		return nil
	}
	if err := f.check(name); err != nil {
		return err
	}
	f.ensured = append(f.ensured, project+"@"+name)
	return nil
}

func handlerWithHosts(t *testing.T) (*Handler, *fakeHosts, *fakeWT, *state.State) {
	t.Helper()
	h, _, _, localWT, _, st := newTestHandler(t, "category")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	hs := &fakeHosts{name: "build1", wt: &fakeWT{path: "/srv/work/demo-wt", scratchBase: t.TempDir()}, workspace: "/srv/work"}
	h.SetHosts(hs)
	return h, hs, localWT, st
}

func TestSessionCreateOnHostUsesRemoteWorktree(t *testing.T) {
	h, hs, localWT, st := handlerWithHosts(t)
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "host", "build1", "project", "app")); err != nil {
		t.Fatal(err)
	}
	if len(hs.wt.created) != 1 {
		t.Fatalf("the remote worktree must be the one created, got %v", hs.wt.created)
	}
	if len(localWT.created) != 0 {
		t.Fatalf("the local worktree must stay untouched, got %v", localWT.created)
	}
	if got := hs.wt.createdRepos[0]; got != "/srv/work/app" {
		t.Fatalf("repo must be resolved under the host workspace, got %q", got)
	}
	sess, ok := st.FindSession("demo")
	if !ok || sess.Host != "build1" {
		t.Fatalf("the session must record its host, got %+v", sess)
	}
	if len(hs.ensured) != 1 || hs.ensured[0] != "app@build1" {
		t.Fatalf("the project must be ensured on the host, got %v", hs.ensured)
	}
}

func TestSessionCreateOnAHostSaysWhereItRunsAndUnderWhichAccount(t *testing.T) {
	for _, tc := range []struct {
		account string
		shown   string
	}{
		{"perso", "perso"},
		{"", clitext.NewMessages().For(i18n.English).Text(clitext.SessionAccountVendorDefault, nil)},
	} {
		h, _, _, _ := handlerWithHosts(t)
		reply, err := plain(h.sessionCreateRun(localCtx(), args("name", "demo", "host", "build1", "project", "app", "vendor", "banyan", "account", tc.account)))
		if err != nil {
			t.Fatal(err)
		}
		want := clitext.NewMessages().For(i18n.English).Text(clitext.SessionHostBanner, clitext.Params{clitext.ParamHost: "build1", clitext.ParamAccount: tc.shown})
		if !strings.Contains(reply, want) {
			t.Fatalf("reply %q, want it to say %q", reply, want)
		}
	}
}

func TestSessionCreateSaysWhereItRunsInTheLanguageOfTheSession(t *testing.T) {
	h, _, _, _ := handlerWithHosts(t)
	reply, err := plain(h.sessionCreateRun(localCtx(), args("name", "demo", "host", "build1", "vendor", "banyan", "account", "perso", "lang", "fr")))
	if err != nil {
		t.Fatal(err)
	}
	french := clitext.NewMessages().For(i18n.French)
	for _, want := range []string{
		french.Text(clitext.SessionHostBanner, clitext.Params{clitext.ParamHost: "build1", clitext.ParamAccount: "perso"}),
		french.Text(clitext.SessionNoProjectBanner, nil),
	} {
		if !strings.Contains(reply, want) {
			t.Fatalf("reply %q, want it to say %q", reply, want)
		}
	}
}

func TestSessionCreateHereNamesNoHost(t *testing.T) {
	h, _, _, _ := handlerWithHosts(t)
	reply, err := plain(h.sessionCreateRun(localCtx(), args("name", "demo", "host", fleet.Local)))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(reply, "host") {
		t.Fatalf("a session of this machine must name no host: %q", reply)
	}
}

func TestSessionCreateLocalHostIsThisMachine(t *testing.T) {
	h, hs, localWT, st := handlerWithHosts(t)
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "host", fleet.Local)); err != nil {
		t.Fatal(err)
	}
	if len(localWT.created) != 1 {
		t.Fatalf("`local` must run here, got local=%v remote=%v", localWT.created, hs.wt.created)
	}
	sess, _ := st.FindSession("demo")
	if sess.Host != "" {
		t.Fatalf("`local` must be stored as the empty host, got %q", sess.Host)
	}
}

func TestSessionCreateTakesTheAgentDefaultHost(t *testing.T) {
	h, hs, _, st := handlerWithHosts(t)
	if _, err := storeOf(t, h).Create(agent.CreateSpec{Name: "nova", Host: "build1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "agent", "nova")); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("demo")
	if sess.Host != "build1" {
		t.Fatalf("the agent's default host must apply, got %q", sess.Host)
	}
	if want := hs.wt.ScratchPath("/srv/work", "demo"); len(hs.materialized) != 1 || hs.materialized[0] != want {
		t.Fatalf("the agent must be materialized in the host scratch folder %q, got %v", want, hs.materialized)
	}
}

func TestSessionCreateExplicitHostBeatsTheAgentDefault(t *testing.T) {
	h, _, localWT, st := handlerWithHosts(t)
	localWT.path = t.TempDir()
	if _, err := storeOf(t, h).Create(agent.CreateSpec{Name: "nova", Host: "build1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "agent", "nova", "host", fleet.Local)); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("demo")
	if sess.Host != "" {
		t.Fatalf("an explicit --host must win over the agent's default, got %q", sess.Host)
	}
	if len(localWT.created) != 1 {
		t.Fatalf("the session must run here, got %v", localWT.created)
	}
}

func TestSessionCreateRefusesAnUnknownHost(t *testing.T) {
	h, _, localWT, st := handlerWithHosts(t)
	_, err := h.sessionCreateRun(localCtx(), args("name", "demo", "host", "nowhere"))
	if err == nil {
		t.Fatal("an unregistered host must refuse the create")
	}
	if !strings.Contains(err.Error(), "nowhere") {
		t.Fatalf("the refusal must name the host, got %v", err)
	}
	if _, ok := st.FindSession("demo"); ok {
		t.Fatal("no session row may survive a refused create")
	}
	if len(localWT.created) != 0 {
		t.Fatalf("nothing may be created locally as a fallback, got %v", localWT.created)
	}
}

func TestSessionCreateRefusesCloneOnAHost(t *testing.T) {
	h, _, _, st := handlerWithHosts(t)
	if err := st.SetWorkspace(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	_, err := h.sessionCreateRun(localCtx(), args("name", "demo", "host", "build1", "clone", "owner/repo"))
	if err == nil || !strings.Contains(err.Error(), "clone") {
		t.Fatalf("clone onto a host must refuse, got %v", err)
	}
}

func TestSessionCreateRefusesAHostThatIsNotReady(t *testing.T) {
	h, hs, _, st := handlerWithHosts(t)
	hs.notReady = errors.New("host \"build1\" runs herrscher abc but this daemon builds def")
	_, err := h.sessionCreateRun(localCtx(), args("name", "demo", "host", "build1"))
	if err == nil || !strings.Contains(err.Error(), "this daemon builds def") {
		t.Fatalf("a host that cannot carry a session must refuse the create, got %v", err)
	}
	if len(hs.wt.created) != 0 {
		t.Fatalf("nothing may be created before the refusal, got %v", hs.wt.created)
	}
	if _, ok := st.FindSession("demo"); ok {
		t.Fatal("no session row may survive a refused create")
	}
}

func TestSessionCloseWorksOnAHostThatIsNoLongerReady(t *testing.T) {
	h, hs, _, st := handlerWithHosts(t)
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "host", "build1")); err != nil {
		t.Fatal(err)
	}
	hs.notReady = errors.New("version drift")
	if _, err := h.sessionCloseRun(localCtx(), args("name", "demo")); err != nil {
		t.Fatalf("close must not depend on the host being ready for a new session: %v", err)
	}
	if len(hs.wt.removedScrap) != 1 {
		t.Fatalf("close must still remove the remote scratch folder, got %v", hs.wt.removedScrap)
	}
	if _, ok := st.FindSession("demo"); ok {
		t.Fatal("the session row must be gone")
	}
}

func TestSessionCloseRemovesTheWorktreeWhereItIs(t *testing.T) {
	h, hs, localWT, _ := handlerWithHosts(t)
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "host", "build1")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCloseRun(localCtx(), args("name", "demo")); err != nil {
		t.Fatal(err)
	}
	if len(hs.wt.removedScrap) != 1 {
		t.Fatalf("close must remove the remote scratch folder, got %v", hs.wt.removedScrap)
	}
	if len(localWT.removed) != 0 || len(localWT.removedScrap) != 0 {
		t.Fatalf("close must not touch the local worktree, got %v %v", localWT.removed, localWT.removedScrap)
	}
}

func TestSessionCreateRefusesUnknownApprovalMode(t *testing.T) {
	h, _, localWT, st := handlerWithHosts(t)
	_, err := h.sessionCreateRun(localCtx(), args("name", "demo", "approvals", "loose"))
	if err == nil || !strings.Contains(err.Error(), "ask, accept-edits, plan, auto, bypass, strict or smart") {
		t.Fatalf("got %v, want a refusal naming every mode", err)
	}
	if _, ok := st.FindSession("demo"); ok {
		t.Fatal("no session row may survive a refused create")
	}
	if len(localWT.created) != 0 {
		t.Fatalf("nothing may be created before the refusal, got %v", localWT.created)
	}
}

func TestSessionCreateStoresTheApprovalMode(t *testing.T) {
	h, _, _, st := handlerWithHosts(t)
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "approvals", "bypass")); err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, ok := st.FindSession("demo")
	if !ok || sess.Approvals != "bypass" {
		t.Fatalf("got %q ok=%v, want bypass", sess.Approvals, ok)
	}
}

func TestSessionCreateOnHostMaterializesInBypass(t *testing.T) {
	h, hs, _, _ := handlerWithHosts(t)
	if _, err := storeOf(t, h).Create(agent.CreateSpec{Name: "nova", Host: "build1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "agent", "nova", "approvals", "bypass")); err != nil {
		t.Fatal(err)
	}
	if len(hs.materialized) != 1 {
		t.Fatalf("bypass must materialize on the host, got %v", hs.materialized)
	}
}

func TestSessionCreateOnHostMaterializesByDefault(t *testing.T) {
	h, hs, _, _ := handlerWithHosts(t)
	if _, err := storeOf(t, h).Create(agent.CreateSpec{Name: "nova", Host: "build1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "agent", "nova")); err != nil {
		t.Fatal(err)
	}
	if len(hs.materialized) != 1 {
		t.Fatalf("an unset mode must materialize on the host, got %v", hs.materialized)
	}
}

func TestSessionCreateKeepsTheModeItWarnedAbout(t *testing.T) {
	h, _, _, st := handlerWithHosts(t)
	out, err := plain(h.sessionCreateRun(localCtx(), args("name", "demo", "approvals", "ask")))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !strings.Contains(out, "ungated") {
		t.Fatalf("create said %q, want a warning that the mode binds nothing", out)
	}
	sess, ok := st.FindSession("demo")
	if !ok || sess.Approvals != "ask" {
		t.Fatalf("the session must exist with the mode asked for, got %q ok=%v", sess.Approvals, ok)
	}
}

func TestSessionCreateOnHostDoesNotTakeTheWorktreeARenamedRemoteSessionKept(t *testing.T) {
	h, hs, _, st := handlerWithHosts(t)
	kept := hs.wt.Path("/srv/work/app", "alpha")
	hs.wt.path = kept
	if _, err := h.sessionCreateRun(localCtx(), args("name", "alpha", "host", "build1", "project", "app")); err != nil {
		t.Fatal(err)
	}
	renameSession(t, h, "alpha", "beta")

	_, err := h.sessionCreateRun(localCtx(), args("name", "alpha", "host", "build1", "project", "app"))
	if !errors.Is(err, ErrWorkspaceTaken) {
		t.Fatalf("err = %v, want %v", err, ErrWorkspaceTaken)
	}
	if len(hs.wt.created) != 1 {
		t.Fatalf("the refused create asked the host for a worktree: %v", hs.wt.created)
	}
	if _, found := st.FindSession("alpha"); found {
		t.Fatal("the refused create recorded a session alpha")
	}
	if beta, _ := st.FindSession("beta"); beta.Worktree != kept || beta.Host != "build1" {
		t.Fatalf("beta = %+v, want it to keep %q on build1", beta, kept)
	}
}
