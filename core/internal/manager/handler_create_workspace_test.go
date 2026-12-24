package manager

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionCreateUsesQualifiedTitle(t *testing.T) {
	tests := []struct {
		name        string
		instanceID  string
		channelKind string
		setHome     state.HomeRef
		logical     string
		wantTitle   string
	}{
		{
			name:        "category-namespaced",
			instanceID:  "alice",
			channelKind: "",
			setHome:     state.HomeRef{ID: "cat1", Type: "category"},
			logical:     "foo",
			wantTitle:   "alice__foo",
		},
		{
			name:        "forum-namespaced",
			instanceID:  "bob",
			channelKind: "forum",
			setHome:     state.HomeRef{ID: "f1", Type: "forum"},
			logical:     "foo",
			wantTitle:   "forum:bob__foo",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, d, _, _, _, st := newTestHandler(t, tt.channelKind)
			st.InstanceID = tt.instanceID
			if err := st.SetHome(tt.setHome); err != nil {
				t.Fatal(err)
			}
			if _, err := h.sessionCreateRun(localCtx(), args("name", tt.logical)); err != nil {
				t.Fatal(err)
			}
			if len(d.created) != 1 || d.created[0] != tt.wantTitle {
				t.Fatalf("created titles = %+v, want [%q]", d.created, tt.wantTitle)
			}
			if _, ok := st.FindSession(tt.logical); !ok {
				t.Fatalf("session must be keyed by logical name %q", tt.logical)
			}
		})
	}
}

func TestSessionCreateUsesWorkspaceProject(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetWorkspace("/ws"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "project", "myproj")); err != nil {
		t.Fatal(err)
	}
	if len(wt.createdRepos) != 1 || wt.createdRepos[0] != "/ws/myproj" {
		t.Fatalf("expected Create on /ws/myproj, got %+v", wt.createdRepos)
	}
	sess, _ := st.FindSession("demo")
	if sess.Project != "myproj" {
		t.Fatalf("session.Project not persisted: %+v", sess)
	}
}

func TestSessionCreateNoProjectPlacesTheSessionInANeutralScratchFolder(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetWorkspace("/ws"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo")); err != nil {
		t.Fatalf("no-project create with workspace root should succeed, got: %v", err)
	}
	if len(wt.createdRepos) != 0 {
		t.Fatalf("a session without project must not check out a worktree, got %+v", wt.createdRepos)
	}
	if !slices.Equal(wt.scratched, []string{"demo"}) {
		t.Fatalf("expected one scratch folder for demo, got %+v", wt.scratched)
	}
	sess, _ := st.FindSession("demo")
	if !sess.Scratch || sess.Worktree != wt.ScratchPath("/ws", "demo") {
		t.Fatalf("session = scratch %v worktree %q, want the neutral folder %q", sess.Scratch, sess.Worktree, wt.ScratchPath("/ws", "demo"))
	}
}

func TestSessionCreateRejectsProjectTraversal(t *testing.T) {
	for _, p := range []string{"../escape", "a/b", "..", "with space"} {
		h, d, _, wt, _, st := newTestHandler(t, "")
		if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
			t.Fatal(err)
		}
		if err := st.SetWorkspace("/ws"); err != nil {
			t.Fatal(err)
		}
		if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "project", p)); err == nil {
			t.Fatalf("project %q: expected rejection", p)
		}
		if len(wt.created) != 0 || len(d.created) != 0 {
			t.Fatalf("project %q: nothing should be created", p)
		}
	}
}

func TestSessionCreateWithoutWorkspace(t *testing.T) {
	h, d, _, wt, _, st := newTestHandler(t, "")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo")); err != nil {
		t.Fatal(err)
	}
	if len(d.created) != 1 || len(wt.created) != 1 {
		t.Fatalf("create without a workspace should still work: ch=%v wt=%v", d.created, wt.created)
	}
}

func TestSessionCreateClonesThenUsesProject(t *testing.T) {
	h, _, _, wt, fg, st := newTestHandler(t, "")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetWorkspace("/ws"); err != nil {
		t.Fatal(err)
	}
	fg.cloneDir = "/ws/app"
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "clone", "me/app")); err != nil {
		t.Fatal(err)
	}
	if len(fg.cloned) != 1 || fg.cloned[0] != "me/app" {
		t.Fatalf("expected clone of me/app, got %+v", fg.cloned)
	}
	if len(wt.createdRepos) != 1 || wt.createdRepos[0] != "/ws/app" {
		t.Fatalf("expected Create on /ws/app, got %+v", wt.createdRepos)
	}
	sess, _ := st.FindSession("demo")
	if sess.Project != "app" {
		t.Fatalf("project should be derived from clone: %+v", sess)
	}
}

func TestSessionCreateCloneErrorSurfaces(t *testing.T) {
	h, d, _, wt, fg, st := newTestHandler(t, "")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetWorkspace("/ws"); err != nil {
		t.Fatal(err)
	}
	fg.cloneErr = errors.New("auth required")
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "clone", "me/app")); err == nil {
		t.Fatal("expected clone error")
	}
	if len(wt.created) != 0 || len(d.created) != 0 {
		t.Fatalf("nothing should be created after clone failure")
	}
}

func TestSessionCreateCloneWithoutForgeConnectionSaysHowToConnect(t *testing.T) {
	h, d, _, wt, fg, st := newTestHandler(t, "")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetWorkspace("/ws"); err != nil {
		t.Fatal(err)
	}
	fg.cloneErr = fmt.Errorf("clone: %w", contracts.ErrForgeNotConnected)
	_, err := h.sessionCreateRun(localCtx(), args("name", "demo", "clone", "me/app"))
	if err == nil || !strings.Contains(err.Error(), "herrscher connect login "+forgeport.Name()) {
		t.Fatalf("err = %v, want the connect hint", err)
	}
	if len(wt.created) != 0 || len(d.created) != 0 {
		t.Fatalf("nothing should be created without a connection")
	}
}

func TestSessionCreateRejectedAtLimit(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	for i := range maxSessions {
		if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: fmt.Sprintf("s%d", i), ChannelID: fmt.Sprintf("c%d", i), Type: "text"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "overflow")); err == nil {
		t.Fatal("expected create to be rejected at the session limit")
	}
}

func TestSessionCreateAdoptsAnExistingChannel(t *testing.T) {
	h, d, sup, _, _, st := newTestHandler(t, "")
	st.Home = state.TerminalHome()
	out, err := plain(h.sessionCreateRun(localCtx(), args("name", "ch-123", "channel-id", "123", "shared", "true")))
	if err != nil {
		t.Fatalf("create with channel-id failed: %v", err)
	}
	if len(d.created) != 0 {
		t.Fatalf("adopting a channel still created one: %+v", d.created)
	}
	sess, ok := st.FindSession("ch-123")
	if !ok || sess.ChannelID != "123" || sess.Type != "text" {
		t.Fatalf("session not bound to the adopted channel: %+v ok=%v", sess, ok)
	}
	if !slices.Equal(sess.Gateways, []string{"chat"}) {
		t.Fatalf("adopted conversation in the terminal home got gateways %v, want the chat gateway by adoption", sess.Gateways)
	}
	if len(sup.started) != 1 {
		t.Fatalf("bridge not started: %+v", sup.started)
	}
	if out == "" {
		t.Fatal("create returned no banner")
	}
}

func TestASessionAdoptingAConversationOfItsGatewayIsAnnouncedThere(t *testing.T) {
	h, home, _, _, _, st := newTestHandler(t, "")
	router := &recordingNoticeRouter{}
	h.SetNoticeRouter(router)
	own := &fakeChannelAdmin{}
	h.SetGatewayAdmins(map[string]contracts.ChannelAdmin{"wireless": own, "chat": home})

	out, err := plain(h.sessionCreateRun(localCtx(), args("name", "tg-42", "channel-id", "42", "gateways", "wireless", "shared", "true")))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(router.channels) == 0 || router.channels[0] != "42" || len(router.gateways[0]) != 1 || router.gateways[0][0] != "wireless" {
		t.Fatalf("banner routed to channels %q gateways %q, want channel 42 on wireless", router.channels, router.gateways)
	}
	if out == "" {
		t.Fatal("create returned no banner")
	}
	sess, _ := st.FindSession("tg-42")
	if got := h.adminFor(sess); got != own {
		t.Fatalf("the session is named through %T, not its own gateway", got)
	}
}

func TestASessionAdoptingAConversationWithNoAdminAtAllStillStarts(t *testing.T) {
	st := state.NewState(t.TempDir() + "/s.json")
	h := NewHandler(clitext.NewMessages(), nil, &fakeSup{}, &fakeWT{path: "/wt/x", scratchBase: t.TempDir()}, &fakeForge{}, &fakeUpdater{version: "abc1234"}, agent.NewStore(t.TempDir()), st, "banyan", t.TempDir(), []string{"chat"}, nil, nil, registrySource(st))

	if _, err := plain(h.sessionCreateRun(localCtx(), args("name", "tg-42", "channel-id", "42", "gateways", "wireless", "shared", "true"))); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, ok := st.FindSession("tg-42"); !ok {
		t.Fatal("the session was not recorded")
	}
}

func TestASessionAdoptedForAGatewayThatIsNotRunningSaysNothingThroughTheHome(t *testing.T) {
	h, home, _, _, _, st := newTestHandler(t, "")
	h.SetGatewayAdmins(map[string]contracts.ChannelAdmin{"chat": home})

	if _, err := plain(h.sessionCreateRun(localCtx(), args("name", "tg-43", "channel-id", "43", "gateways", "wireless", "shared", "true"))); err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(home.sent) != 0 {
		t.Fatalf("the home gateway posted %+v into a conversation it does not own", home.sent)
	}
	sess, _ := st.FindSession("tg-43")
	if got := channelRef(h.adminFor(sess), sess.ChannelID); got != "43" {
		t.Fatalf("listed as %q, want the raw id", got)
	}
}

func TestSettingAHomeWithoutAnyChannelAdminIsRefused(t *testing.T) {
	st := state.NewState(t.TempDir() + "/s.json")
	h := NewHandler(clitext.NewMessages(), nil, &fakeSup{}, &fakeWT{path: "/wt/x", scratchBase: t.TempDir()}, &fakeForge{}, &fakeUpdater{version: "abc1234"}, agent.NewStore(t.TempDir()), st, "banyan", t.TempDir(), []string{"chat"}, nil, nil, registrySource(st))

	if _, err := h.setHomeRun(context.Background(), args("channel", "c1")); !errors.Is(err, ErrNoChannelAdmin) {
		t.Fatalf("set home = %v", err)
	}
}

func TestCreatingASessionWithoutAnyChannelAdminIsRefusedNotAPanic(t *testing.T) {
	st := state.NewState(t.TempDir() + "/s.json")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(clitext.NewMessages(), nil, &fakeSup{}, &fakeWT{path: "/wt/x", scratchBase: t.TempDir()}, &fakeForge{}, &fakeUpdater{version: "abc1234"}, agent.NewStore(t.TempDir()), st, "banyan", t.TempDir(), []string{"chat"}, nil, nil, registrySource(st))

	for _, input := range []contracts.Input{args("name", "a1"), args("name", "a2", "under", "c1")} {
		if _, err := h.sessionCreateRun(localCtx(), input); !errors.Is(err, ErrNoChannelAdmin) {
			t.Fatalf("create %v = %v, want the refusal", input.Args, err)
		}
	}
}

func TestArchivingWithoutAnyChannelAdminSaysTheChannelStaysOpen(t *testing.T) {
	st := state.NewState(t.TempDir() + "/s.json")
	h := NewHandler(clitext.NewMessages(), nil, &fakeSup{}, &fakeWT{path: "/wt/x", scratchBase: t.TempDir()}, &fakeForge{}, &fakeUpdater{version: "abc1234"}, agent.NewStore(t.TempDir()), st, "banyan", t.TempDir(), []string{"chat"}, nil, nil, registrySource(st))

	if note := h.tidyChannel(context.Background(), state.Session{Person: authz.LocalPersonID, Name: "s1", ChannelID: "c1", Owned: true}); note == "" {
		t.Fatal("the channel stayed open without a word")
	}
}
