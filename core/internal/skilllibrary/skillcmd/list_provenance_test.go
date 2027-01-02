package skillcmd

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func followed(t *testing.T, b *bench, origin, ref string, skills ...string) skilllibrary.Follow {
	t.Helper()
	var named []skilllibrary.FollowedSkill
	for _, name := range skills {
		named = append(named, skilllibrary.FollowedSkill{Name: name})
	}
	follow, err := b.library.AddFollow(t.Context(), skilllibrary.Follow{
		Origin: origin,
		Ref:    ref,
		Owner:  owner(t, skilllibrary.OwnerPerson, authz.LocalPersonID),
		By:     mustAuthorOf(t, authz.LocalPersonID),
		Skills: named,
	})
	if err != nil {
		t.Fatal(err)
	}
	return follow
}

func mustAuthorOf(t *testing.T, person string) skilllibrary.Author {
	t.Helper()
	author, err := skilllibrary.NewAuthor(person)
	if err != nil {
		t.Fatal(err)
	}
	return author
}

func TestAFollowedSkillNamesItsRepositoryWithoutARefWhenThereIsNone(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "notes", "--body="+markdown("notes", "one"))
	followed(t, b, "https://example.com/org/skills.git", "", "notes")
	text := b.mustRunJSON(t, local, "list")
	listed := rowNamed(t, b.rows(t, local), "notes")
	if listed.Provenance == nil || listed.Provenance.Kind != provenanceRepo || listed.Provenance.Name != "https://example.com/org/skills.git" || listed.Provenance.Ref != "" {
		t.Fatalf("provenance = %+v, want the repository and no ref", listed.Provenance)
	}
	if strings.Contains(text, `"ref"`) {
		t.Fatalf("list = %s, want no ref key when the repository names none", text)
	}
}

func TestAFollowedSkillCarriesTheRefOfItsRepository(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "notes", "--body="+markdown("notes", "one"))
	followed(t, b, "https://example.com/org/skills.git", "v2", "notes")
	listed := rowNamed(t, b.rows(t, local), "notes")
	if listed.Provenance == nil || listed.Provenance.Ref != "v2" {
		t.Fatalf("provenance = %+v, want ref v2", listed.Provenance)
	}
}

func TestTheFirstRepositoryByIDNamesASkillFollowedByTwo(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "notes", "--body="+markdown("notes", "one"))
	followed(t, b, "https://example.com/first.git", "", "notes")
	followed(t, b, "https://example.com/second.git", "", "notes")
	listed := rowNamed(t, b.rows(t, local), "notes")
	if listed.Provenance == nil || listed.Provenance.Name != "https://example.com/first.git" {
		t.Fatalf("provenance = %+v, want the first repository by id", listed.Provenance)
	}
}

func TestAFollowedOriginDoesNotShowItsCredentials(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "notes", "--body="+markdown("notes", "one"))
	followed(t, b, "https://deploy:S3cr3tToken@example.com/org/skills.git", "", "notes")
	text := b.mustRunJSON(t, local, "list")
	listed := rowNamed(t, b.rows(t, local), "notes")
	if listed.Provenance == nil || listed.Provenance.Name != "https://example.com/org/skills.git" {
		t.Fatalf("provenance = %+v, want the origin without its credentials", listed.Provenance)
	}
	if strings.Contains(text, "S3cr3tToken") || strings.Contains(text, "deploy:") {
		t.Fatalf("list = %s, want the credentials of the origin hidden", text)
	}
}

func TestARequesterWhoMayNotSeeTheRepositoryGetsNoProvenance(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "ali", "--body="+markdown("ali", "mine"))
	followed(t, b, "https://example.com/org/skills.git", "", "ali")
	if listed := rowNamed(t, b.rows(t, alice), "ali"); listed.Provenance != nil {
		t.Fatalf("provenance = %+v for a requester who may not see the repository", listed.Provenance)
	}
}

func TestALearnedProjectSkillNamesItsProject(t *testing.T) {
	b := newBench(t)
	b.memory = holding(learned("pool/skills/deploy", "Deploy", nil))
	listed := onlyRow(t, b)
	if listed.Provenance == nil || listed.Provenance.Kind != provenanceMemory || listed.Provenance.Name != "pool" {
		t.Fatalf("provenance = %+v, want the memory of project pool", listed.Provenance)
	}
}

func TestALearnedAgentSkillHasNoProvenance(t *testing.T) {
	b := newBench(t)
	b.memory = holding(learned("agents/alpha/skills/deploy", "Deploy", nil))
	if listed := onlyRow(t, b); listed.Provenance != nil {
		t.Fatalf("provenance = %+v, want none for an agent skill", listed.Provenance)
	}
}

func TestAPlainLearnedKeyHasNoProvenance(t *testing.T) {
	if got := memoryProvenance("deploy"); got != nil {
		t.Fatalf("memoryProvenance(deploy) = %+v, want none", got)
	}
}

func TestASkillCreatedForAPersonIsNotMarkedEverShared(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "notes", "--body="+markdown("notes", "one"))
	if listed := onlyRow(t, b); listed.EverShared || listed.Owner != ownerMe {
		t.Fatalf("row = %+v, want not ever shared and owned by me", listed)
	}
}

func TestASkillSharedToAProjectThenGivenBackToMeStaysEverShared(t *testing.T) {
	b := newBench(t)
	b.project(t, "pool", circle{writers: []string{authz.LocalPersonID}})
	b.mustRun(t, local, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, local, "share", "notes", "--owner", "project:pool")
	b.mustRun(t, local, "share", "notes", "--owner", ownerMe)
	listed := onlyRow(t, b)
	if !listed.EverShared || listed.Owner != ownerMe || listed.Scope != scopeUser {
		t.Fatalf("row = %+v, want ever shared, owned by me again", listed)
	}
}

func TestAnotherPersonIsNamedByTheirIdentifier(t *testing.T) {
	c := commands{}
	if got := c.ownerLabel(authz.Actor{Person: authz.LocalPersonID}, owner(t, skilllibrary.OwnerPerson, aliceOwner)); got != ownerPerson+aliceOwner {
		t.Fatalf("ownerLabel = %q, want the identifier of the other person", got)
	}
	if got := c.ownerLabel(authz.Actor{Person: authz.LocalPersonID}, owner(t, skilllibrary.OwnerPerson, authz.LocalPersonID)); got != ownerMe {
		t.Fatalf("ownerLabel = %q, want me", got)
	}
}

func TestACopyNamesTheHostItWasFoundOn(t *testing.T) {
	found := []skilllibrary.FoundCopy{{Name: "notes", Root: "/srv/skills", Dir: "/srv/skills/notes"}}
	views := copyViews(found, "notes", "daemon-host")
	if len(views) != 1 || views[0].Host != "daemon-host" {
		t.Fatalf("copies = %+v, want one copy on daemon-host", views)
	}
}

func TestAnUnreadableHostLeavesTheHostOut(t *testing.T) {
	c := commands{Needs: Needs{Hostname: func() (string, error) { return "", errors.New("no host name") }}}
	if got := c.hostName(); got != "" {
		t.Fatalf("hostName = %q, want none when the host cannot be read", got)
	}
}
