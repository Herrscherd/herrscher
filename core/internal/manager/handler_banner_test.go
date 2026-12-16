package manager

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionBanner(t *testing.T) {
	const repo = "/home/me/proj"
	cases := []struct {
		name     string
		worktree string
		branch   string
		shared   bool
		want     []string
		absent   []string
	}{
		{
			name:     "isolated",
			worktree: "/home/me/proj/.herrscher-sessions/demo",
			branch:   "session/demo",
			shared:   false,
			want: []string{
				"🚀 Session **demo** ready.",
				"Project: **proj** (`/home/me/proj`)",
				"Mode: isolated worktree",
				"Worktree: `/home/me/proj/.herrscher-sessions/demo`",
				"Branch: `session/demo`",
				"Command: `banyan`",
			},
			absent: []string{"main checkout", "not a git repo"},
		},
		{
			name:     "shared main checkout",
			worktree: "",
			branch:   "session/demo",
			shared:   true,
			want: []string{
				"🚀 Session **demo** ready.",
				"Project: **proj** (`/home/me/proj`)",
				"Mode: shared (main checkout)",
				"Branch: none (runs on current branch)",
				"Command: `banyan`",
			},
			absent: []string{"Worktree:", "isolated worktree", "not a git repo"},
		},
		{
			name:     "non-git shared",
			worktree: "",
			branch:   "session/demo",
			shared:   false,
			want: []string{
				"🚀 Session **demo** ready.",
				"Project: **proj** (`/home/me/proj`)",
				"Mode: shared (not a git repo)",
				"Command: `banyan`",
			},
			absent: []string{"Worktree:", "Branch:", "isolated worktree", "main checkout"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := renderedBanner(t, repo, "demo", tc.worktree, tc.branch, "banyan", "", tc.shared)
			for _, s := range tc.want {
				if !strings.Contains(got, s) {
					t.Errorf("banner missing %q\n--- got ---\n%s", s, got)
				}
			}
			for _, s := range tc.absent {
				if strings.Contains(got, s) {
					t.Errorf("banner unexpectedly contains %q\n--- got ---\n%s", s, got)
				}
			}
		})
	}
}

func TestSessionBannerEmptyRepo(t *testing.T) {
	got := renderedBanner(t, "", "demo", "", "session/demo", "banyan", "", true)
	if strings.Contains(got, "Project") {
		t.Errorf("session without repo must have no project line, got:\n%s", got)
	}
	if strings.Contains(got, "**-**") || strings.Contains(got, "(`") {
		t.Errorf("session without repo must have no project mark nor repo path, got:\n%s", got)
	}
}

func TestSessionBannerNamesTheRequestedModel(t *testing.T) {
	got := renderedBanner(t, "/home/me/proj", "demo", "", "session/demo", "banyan --model banyan-opal-4-8", "banyan-opal-5", true)
	if !strings.Contains(got, "Model: `banyan-opal-5`") {
		t.Errorf("banner must name the requested model, got:\n%s", got)
	}
}

type createBannerCase struct {
	name        string
	channelKind string
	homeRef     state.HomeRef
	wtPath      string
	shared      bool
	wantReply   []string
	wantSend    []string
}

func TestSessionCreateBanner(t *testing.T) {
	cases := []createBannerCase{
		{
			name:        "category isolated",
			channelKind: "",
			homeRef:     state.HomeRef{ID: "cat1", Type: "category"},
			wtPath:      "/wt/x",
			shared:      false,
			wantReply: []string{
				"✅ Running on REF(new-inst__demo).",
				"Mode: isolated worktree",
				"Worktree: `/wt/x`",
				"Branch: `session/inst/demo`",
				"Command: `banyan`",
			},
			wantSend: []string{"Mode: isolated worktree", "Worktree: `/wt/x`"},
		},
		{
			name:        "category non-git shared",
			channelKind: "",
			homeRef:     state.HomeRef{ID: "cat1", Type: "category"},
			wtPath:      "",
			shared:      false,
			wantReply: []string{
				"✅ Running on REF(new-inst__demo).",
				"Mode: shared (not a git repo)",
			},
			wantSend: []string{"Mode: shared (not a git repo)"},
		},
		{
			name:        "category shared:true",
			channelKind: "",
			homeRef:     state.HomeRef{ID: "cat1", Type: "category"},
			wtPath:      "/wt/x",
			shared:      true,
			wantReply: []string{
				"Mode: shared (main checkout)",
				"Branch: none (runs on current branch)",
			},
			wantSend: []string{"Mode: shared (main checkout)"},
		},
		{
			name:        "forum isolated",
			channelKind: "forum",
			homeRef:     state.HomeRef{ID: "forum1", Type: "forum"},
			wtPath:      "/wt/x",
			shared:      false,
			wantReply: []string{
				"✅ Running on REF(post-inst__demo).",
				"Mode: isolated worktree",
			},
			wantSend: []string{"Mode: isolated worktree"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertCreateBanner(t, tc)
		})
	}
}

func renderedBanner(t *testing.T, repo, name, worktree, branch, cmd, modelID string, shared bool) string {
	t.Helper()
	return renderedNotice(t, sessionBannerNotice(repo, name, worktree, branch, cmd, modelID, shared))
}

type recordingNoticeRouter struct {
	sessions []string
	channels []string
	gateways [][]string
	notices  []contracts.Notice
}

func (r *recordingNoticeRouter) Notify(_ context.Context, session string, _ state.HomeRef, gateways []string, channelID string, _ i18n.Language, notice contracts.Notice) {
	r.sessions = append(r.sessions, session)
	r.channels = append(r.channels, channelID)
	r.gateways = append(r.gateways, gateways)
	r.notices = append(r.notices, notice)
}

func assertCreateBanner(t *testing.T, tc createBannerCase) {
	t.Helper()
	h, _, _, wt, _, st := newTestHandler(t, tc.channelKind)
	router := &recordingNoticeRouter{}
	h.SetNoticeRouter(router)
	wt.path = tc.wtPath
	if err := st.SetHome(tc.homeRef); err != nil {
		t.Fatal(err)
	}
	in := args("name", "demo")
	if tc.shared {
		in.Args["shared"] = "true"
	}
	reply, err := cli.Plain(h.sessionCreateRun(localCtx(), in))
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	for _, s := range tc.wantReply {
		if !strings.Contains(reply, s) {
			t.Errorf("reply missing %q\n--- got ---\n%s", s, reply)
		}
	}
	if len(router.notices) != 1 {
		t.Fatalf("expected exactly one in-channel banner, got %d: %+v", len(router.notices), router.notices)
	}
	sess, _ := st.FindSession("demo")
	if router.channels[0] != sess.ChannelID {
		t.Errorf("banner went to %q, want session channel %q", router.channels[0], sess.ChannelID)
	}
	if router.sessions[0] != "" {
		t.Errorf("banner carried session %q, want none: the banner is not a session notice", router.sessions[0])
	}
	banner := renderedNotice(t, router.notices[0])
	for _, s := range tc.wantSend {
		if !strings.Contains(banner, s) {
			t.Errorf("in-channel banner missing %q\n--- got ---\n%s", s, banner)
		}
	}
	if strings.Contains(banner, "Running on") {
		t.Errorf("in-channel banner must not carry the 'Running on' prefix:\n%s", banner)
	}
}
