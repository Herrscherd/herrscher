package lifecycle

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
)

func placed(repo, folder, branch string) workplace.Placed {
	return workplace.Placed{Directory: repo, Folder: folder, Branch: branch}
}

func renderedBanner(t *testing.T, where workplace.Placed, runtime launch.Runtime, shared bool) string {
	t.Helper()
	planned := &birth{session: Session{Name: "demo", Runtime: runtime}, wanted: Wanted{Shared: shared}}
	notices := bannerOf(planned, where, ServerChoice{})
	if len(notices) != 1 {
		t.Fatalf("the banner has %d notices, want one", len(notices))
	}
	text, err := contracts.NewRenderer().Render(i18n.English, notices[0])
	if err != nil {
		t.Fatal(err)
	}
	return text
}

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
			got := renderedBanner(t, placed(repo, tc.worktree, tc.branch), launch.Runtime{Cmd: "banyan"}, tc.shared)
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
	got := renderedBanner(t, placed("", "", "session/demo"), launch.Runtime{Cmd: "banyan"}, true)
	if strings.Contains(got, "Project") {
		t.Errorf("session without repo must have no project line, got:\n%s", got)
	}
	if strings.Contains(got, "**-**") || strings.Contains(got, "(`") {
		t.Errorf("session without repo must have no project mark nor repo path, got:\n%s", got)
	}
}

func TestSessionBannerNamesTheRequestedModel(t *testing.T) {
	got := renderedBanner(t, placed("/home/me/proj", "", "session/demo"), launch.Runtime{Cmd: "banyan --model banyan-opal-4-8", Model: "banyan-opal-5"}, true)
	if !strings.Contains(got, "Model: `banyan-opal-5`") {
		t.Errorf("banner must name the requested model, got:\n%s", got)
	}
}

func TestMCPProfileLineNamesKeptAndDroppedInBothLanguages(t *testing.T) {
	planned := &birth{session: Session{Name: "demo"}}
	homeless := workplace.Placed{Homeless: true}
	notices := bannerOf(planned, homeless, ServerChoice{Applied: true, Role: "worker", Kept: []string{"alpha"}, Dropped: []string{"beta"}})
	if len(notices) != 1 {
		t.Fatalf("an applied profile gave %d notices, want one", len(notices))
	}
	cases := []struct {
		lang i18n.Language
		want string
	}{
		{lang: i18n.English, want: "Profile of role worker: loaded alpha, left out beta."},
		{lang: i18n.French, want: "Profil du rôle worker : chargés alpha, écartés beta."},
	}
	for _, tc := range cases {
		got, err := contracts.NewRenderer().Render(tc.lang, notices[0])
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got, tc.want) {
			t.Fatalf("line = %q, want %q", got, tc.want)
		}
	}
	if left := bannerOf(planned, homeless, ServerChoice{Role: "worker"}); len(left) != 0 {
		t.Fatal("a session without applied profile has a notice")
	}
}

func TestTheIgnoredBaseSaysWhetherTheSessionIsShared(t *testing.T) {
	where := workplace.Placed{Homeless: true, Asked: "session/alpha"}
	for shared, want := range map[bool]contracts.Code{
		true:  contracts.CodeSessionBaseIgnoredShared,
		false: contracts.CodeSessionBaseIgnored,
	} {
		notices := bannerOf(&birth{wanted: Wanted{Shared: shared}}, where, ServerChoice{})
		if len(notices) != 1 || notices[0].Code != want {
			t.Fatalf("shared %v: notices = %+v, want %s", shared, notices, want.Key())
		}
	}
	applied := workplace.Placed{Homeless: true, Asked: "main", Base: "main"}
	if notices := bannerOf(&birth{}, applied, ServerChoice{}); len(notices) != 0 {
		t.Fatalf("an applied base gave %+v", notices)
	}
}
