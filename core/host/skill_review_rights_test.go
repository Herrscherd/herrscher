package host

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func TestReviewRightsLetTheLocalOperatorChangeItsOwnSkillsButNotAGoneOrgs(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	lib := skillLibraryOf(st)
	author, err := skilllibrary.NewAuthor("tester")
	if err != nil {
		t.Fatal(err)
	}
	local, err := skilllibrary.NewOwner(skilllibrary.OwnerPerson, "local")
	if err != nil {
		t.Fatal(err)
	}
	gone, err := skilllibrary.NewOwner(skilllibrary.OwnerOrg, "gone-org")
	if err != nil {
		t.Fatal(err)
	}
	mine := reviewSkillCreated(t, lib, author, "mine", local)
	theirs := reviewSkillCreated(t, lib, author, "theirs", gone)

	permit, err := skillReviewRights(st)()
	if err != nil {
		t.Fatal(err)
	}
	if err := permit(mine); err != nil {
		t.Fatalf("the local operator may not change its own skill: %v", err)
	}
	if err := permit(theirs); !errors.Is(err, skilllibrary.ErrUnknownSkill) {
		t.Fatalf("change of a gone org's skill = %v, want it hidden as ErrUnknownSkill", err)
	}
}

func reviewSkillCreated(t *testing.T, lib *skilllibrary.Library, author skilllibrary.Author, name string, owner skilllibrary.Owner) skilllibrary.Skill {
	t.Helper()
	content := fstest.MapFS{"SKILL.md": {Data: []byte("---\nname: " + name + "\ndescription: a test skill\n---\nbody")}}
	spec := skilllibrary.Spec{Name: name, Owner: owner, Source: skilllibrary.SourceRepo}
	allowAny := func(skilllibrary.Skill) error { return nil }
	if _, _, err := lib.Create(context.Background(), spec, author, content, "", allowAny); err != nil {
		t.Fatal(err)
	}
	skill, err := lib.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	return skill
}
