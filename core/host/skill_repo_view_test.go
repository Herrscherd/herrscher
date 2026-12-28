package host

import (
	"os"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/state/skillview"
)

func TestRepoListShowsEachFollowsStateAndItsCheck(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	repo := skillRepoUpstream(t)
	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "follow", repo, "--yes")

	list := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "list")
	if !strings.Contains(list, repo) {
		t.Fatalf("list lacks the origin: %q", list)
	}
	lib := skilllibrary.Open(skillview.LibraryRoot(st.Path()), nil)
	follows, err := lib.Follows()
	if err != nil || len(follows) != 1 {
		t.Fatalf("follows = %v, %v", follows, err)
	}
	for _, want := range []string{"the default branch", "the whole repository", "owner person:local", "last check", follows[0].Owner.ID(), "commit "} {
		if !strings.Contains(list, want) {
			t.Fatalf("list lacks %q: %q", want, list)
		}
	}
}

func TestRepoListKeepsAFollowWhoseOwnerOrgIsGone(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	repo := skillRepoUpstream(t)
	lib := skilllibrary.Open(skillview.LibraryRoot(st.Path()), nil)
	owner, err := skilllibrary.NewOwner(skilllibrary.OwnerOrg, "gone")
	if err != nil {
		t.Fatal(err)
	}
	author, err := skilllibrary.NewAuthor(skillTestAlice)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.AddFollow(t.Context(), skilllibrary.Follow{Origin: repo, Owner: owner, By: author}); err != nil {
		t.Fatal(err)
	}

	list := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "list")
	if !strings.Contains(list, repo) || !strings.Contains(list, "gone") {
		t.Fatalf("list drops the follow of a gone owner: %q", list)
	}
}

func TestRepoCheckShowsAFollowThatCannotBeReadWithItsReason(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	repo := skillRepoUpstream(t)
	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "follow", repo, "--yes")
	if err := os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}

	text := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "check")
	if !strings.Contains(text, "last check failed") || !strings.Contains(text, "could not be read") {
		t.Fatalf("check does not say the follow failed and why: %q", text)
	}
}

func TestRepoUnfollowWithoutAnIdentifierSaysWhatIsMissing(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)

	_, err := skillTestRun(t, h, authz.LocalPrincipal, "skill", "repo", "unfollow", "")
	if err == nil || !strings.Contains(err.Error(), "give the number of the followed repository") {
		t.Fatalf("unfollow without an identifier = %v, want the missing identifier said", err)
	}
}
