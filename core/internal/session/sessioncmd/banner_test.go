package sessioncmd

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
)

type createBannerCase struct {
	name        string
	channelKind string
	homeRef     home.Ref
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
			homeRef:     home.Ref{ID: "cat1", Type: "category"},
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
			homeRef:     home.Ref{ID: "cat1", Type: "category"},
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
			homeRef:     home.Ref{ID: "cat1", Type: "category"},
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
			homeRef:     home.Ref{ID: "forum1", Type: "forum"},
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

type recordingNoticeRouter struct {
	sessions []string
	channels []string
	gateways [][]string
	notices  []contracts.Notice
}

func (r *recordingNoticeRouter) Notify(_ context.Context, session string, _ home.Ref, gateways []string, channelID string, _ i18n.Language, notice contracts.Notice) {
	r.sessions = append(r.sessions, session)
	r.channels = append(r.channels, channelID)
	r.gateways = append(r.gateways, gateways)
	r.notices = append(r.notices, notice)
}

func assertCreateBanner(t *testing.T, tc createBannerCase) {
	t.Helper()
	h, _, _, wt, _, st := newStage(t, tc.channelKind)
	router := &recordingNoticeRouter{}
	h.notices = router
	wt.path = tc.wtPath
	if err := st.SetHome(tc.homeRef); err != nil {
		t.Fatal(err)
	}
	in := args("name", "demo")
	if tc.shared {
		in.Args["shared"] = "true"
	}
	reply, err := plain(h.needs().create(localCtx(), in))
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
