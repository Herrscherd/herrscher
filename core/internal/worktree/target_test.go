package worktree

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func (w *workshop) locate(t *testing.T, target Target) (string, error) {
	t.Helper()
	return LocateRepository(t.Context(), w.fakeWorkspaces, target)
}

func (w *workshop) link(t *testing.T, name, to string) {
	t.Helper()
	if err := os.Symlink(to, filepath.Join(w.root, name)); err != nil {
		t.Fatal(err)
	}
}

func (w *workshop) addFolder(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(w.root, name)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func newRepositoryOutside(t *testing.T) string {
	t.Helper()
	return newRepositoryAt(t, filepath.Join(t.TempDir(), "external"), "secret")
}

func TestLocateRepositoryReturnsTheFolderOfTheProjectOrOfItsRepository(t *testing.T) {
	shop := newWorkshop(t)
	other := shop.addRepository(t, "other", "feature")
	for target, want := range map[Target]string{
		{Project: "work"}:                      shop.repo,
		{Project: "work", Repository: "other"}: other,
	} {
		got, err := shop.locate(t, target)
		if err != nil || got != want {
			t.Fatalf("LocateRepository(%+v) = %q, %v, want %q", target, got, err, want)
		}
	}
}

func TestLocateRepositoryRefusesPathsAndInvalidNames(t *testing.T) {
	shop := newWorkshop(t)
	for _, name := range []string{"../work", "/etc", ".", "a/b", ".hidden"} {
		_, err := shop.locate(t, Target{Project: name})
		requireRefusal(t, err, RefusedProject, name)
		_, err = shop.locate(t, Target{Project: "work", Repository: name})
		requireRefusal(t, err, RefusedRepository, name)
	}
}

func TestLocateRepositoryRefusesEveryProjectWithoutAWorkspace(t *testing.T) {
	_, err := LocateRepository(t.Context(), &fakeWorkspaces{}, Target{Project: "work"})
	requireRefusal(t, err, RefusedProject, "work")
}

func TestLocateRepositoryRefusesAFolderThatIsNoRepository(t *testing.T) {
	shop := newWorkshop(t)
	shop.addFolder(t, "plain")
	for _, name := range []string{"plain", "ghost"} {
		_, err := shop.locate(t, Target{Project: name})
		requireRefusal(t, err, RefusedProjectFolder, name)
		_, err = shop.locate(t, Target{Project: "work", Repository: name})
		requireRefusal(t, err, RefusedRepository, name)
	}
}

func TestLocateRepositoryRefusesAFolderInsideAnotherRepository(t *testing.T) {
	shop := newWorkshop(t)
	shop.root = shop.repo
	shop.addFolder(t, "inner")

	_, err := shop.locate(t, Target{Project: "inner"})
	requireRefusal(t, err, RefusedProjectFolder, "inner")
}

func TestLocateRepositoryAsksTheWorkspaceBeforeLookingAtTheFolder(t *testing.T) {
	shop := newWorkshop(t)
	shop.refusal = errors.New("not in the project")

	if _, err := shop.locate(t, Target{Project: "work", Repository: "ghost"}); !errors.Is(err, shop.refusal) {
		t.Fatalf("err = %v, want the refusal of the workspace", err)
	}
}

func TestLocateRepositoryRefusesALinkThatLeavesTheWorkspace(t *testing.T) {
	shop := newWorkshop(t)
	parent := filepath.Dir(shop.root)
	gitenvtest.Git(t, parent, "init", "-q")
	linkedOut := filepath.Join(t.TempDir(), "wt")
	gitenvtest.Git(t, shop.repo, "worktree", "add", "-q", "-b", "wt-outside", linkedOut)
	for name, to := range map[string]string{
		"elsewhere": newRepositoryOutside(t),
		"sibling":   newRepositoryAt(t, shop.root+"-evil", "secret"),
		"parent":    parent,
		"worktree":  linkedOut,
	} {
		shop.link(t, name, to)
		_, err := shop.locate(t, Target{Project: name})
		requireRefusal(t, err, RefusedOutside, name)
		_, err = shop.locate(t, Target{Project: "work", Repository: name})
		requireRefusal(t, err, RefusedOutside, name)
	}
}

func TestLocateRepositoryRefusesAGitDirectoryOutsideTheWorkspace(t *testing.T) {
	shop := newWorkshop(t)
	outside := filepath.Join(newRepositoryOutside(t), ".git")
	if err := os.Symlink(outside, filepath.Join(shop.addFolder(t, "linked"), ".git")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shop.addFolder(t, "pointed"), ".git"), []byte("gitdir: "+outside+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"linked", "pointed"} {
		_, err := shop.locate(t, Target{Project: name})
		requireRefusal(t, err, RefusedOutside, name)
	}
}

func TestLocateRepositoryAcceptsAWorkspaceReachedThroughALink(t *testing.T) {
	shop := newWorkshop(t)
	alias := shop.root + "-alias"
	if err := os.Symlink(shop.root, alias); err != nil {
		t.Fatal(err)
	}
	shop.root = alias

	if got, err := shop.locate(t, Target{Project: "work"}); err != nil || got != shop.repo {
		t.Fatalf("LocateRepository = %q, %v, want %q", got, err, shop.repo)
	}
}

func TestLocateRepositoryAcceptsALinkedWorktreeOfTheWorkspace(t *testing.T) {
	shop := newWorkshop(t)
	linked := filepath.Join(shop.root, "wt")
	gitenvtest.Git(t, shop.repo, "worktree", "add", "-q", "-b", "wt-inside", linked)

	if got, err := shop.locate(t, Target{Project: "wt"}); err != nil || got != linked {
		t.Fatalf("LocateRepository = %q, %v, want %q", got, err, linked)
	}
}

func TestLocateRepositoryRefusesWhenGitIsTooOldForPathFormat(t *testing.T) {
	shop := newWorkshop(t)
	putGitInFront(t, func(git string) string {
		return "for arg in \"$@\"; do\n  case \"$arg\" in\n    --path-format*) echo 'unknown option: --path-format' >&2; exit 129;;\n  esac\ndone\nexec " + git + " \"$@\"\n"
	})

	_, err := shop.locate(t, Target{Project: "work"})
	requireRefusal(t, err, RefusedProjectFolder, "work")
}

func TestATargetReadsAPlaceTheWayTheInterfaceWritesIt(t *testing.T) {
	known := []Project{
		{Name: "shop", Repositories: []string{"api", "site"}},
		{Name: "game", Repositories: []string{"engine"}},
	}
	cases := []struct {
		name  string
		own   string
		place string
		want  Target
		found bool
	}{
		{name: "own project", own: "game", want: Target{Project: "game"}, found: true},
		{name: "first repository of an own project that holds several", own: "shop", want: Target{Project: "shop", Repository: "api"}, found: true},
		{name: "own project not recorded", own: "tool", want: Target{Project: "tool"}, found: true},
		{name: "another project", own: "shop", place: "game", want: Target{Project: "game"}, found: true},
		{name: "repository of another project", own: "shop", place: "engine", want: Target{Project: "game"}, found: true},
		{name: "one repository among several", own: "game", place: "site", want: Target{Project: "shop", Repository: "site"}, found: true},
		{name: "project that holds several repositories", own: "game", place: "shop"},
		{name: "unknown place", own: "shop", place: "elsewhere"},
		{name: "session without a project"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, found := TargetAt(known, tc.own, tc.place)
			if got != tc.want || found != tc.found {
				t.Fatalf("TargetAt = %+v, %v, want %+v, %v", got, found, tc.want, tc.found)
			}
		})
	}
}
