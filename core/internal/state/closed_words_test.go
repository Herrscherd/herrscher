package state

import (
	"errors"
	"testing"
)

func TestClosedSetsParseEveryValueAndRefuseUnknown(t *testing.T) {
	t.Parallel()

	for _, role := range ProjectRoles() {
		got, err := ParseProjectRole(string(role))
		if err != nil || got != role {
			t.Fatalf("ParseProjectRole(%q) = %q, %v; want %q", role, got, err, role)
		}
	}
	if _, err := ParseProjectRole("owner"); !errors.Is(err, ErrUnknownProjectRole) {
		t.Fatalf("ParseProjectRole(owner) err = %v; want ErrUnknownProjectRole", err)
	}

	for _, visibility := range Visibilities() {
		got, err := ParseVisibility(string(visibility))
		if err != nil || got != visibility {
			t.Fatalf("ParseVisibility(%q) = %q, %v; want %q", visibility, got, err, visibility)
		}
	}
	if _, err := ParseVisibility("public-link"); !errors.Is(err, ErrUnknownVisibility) {
		t.Fatalf("ParseVisibility(public-link) err = %v; want ErrUnknownVisibility", err)
	}

	for _, kind := range ElementKinds() {
		got, err := ParseElementKind(string(kind))
		if err != nil || got != kind {
			t.Fatalf("ParseElementKind(%q) = %q, %v; want %q", kind, got, err, kind)
		}
	}
	if _, err := ParseElementKind("pipeline"); !errors.Is(err, ErrUnknownElementKind) {
		t.Fatalf("ParseElementKind(pipeline) err = %v; want ErrUnknownElementKind", err)
	}
}

func TestLegacyWordsAreRenamedOnLoad(t *testing.T) {
	t.Parallel()

	s := &State{
		Projects: []Project{{
			Name:       "shop",
			Visibility: Visibility("public-link"),
			Members:    []ProjectMember{{Member: "sam", Role: ProjectRole("ecrire")}, {Member: "lea", Role: ProjectRole("lire")}},
			Journal:    []ProjectChange{{Action: "add", Role: ProjectRole("lire")}},
			Elements:   []ProjectElement{{Visibility: Visibility("public-link")}},
		}},
		ProjectInvites: []ProjectInvite{{Role: ProjectRole("ecrire")}},
	}

	if !s.renameLegacyWordsLocked() {
		t.Fatal("renameLegacyWordsLocked reported no change on legacy words")
	}
	project := s.Projects[0]
	if project.Visibility != VisibilityPublic {
		t.Fatalf("project visibility = %q; want %q", project.Visibility, VisibilityPublic)
	}
	if project.Members[0].Role != ProjectRoleWrite || project.Members[1].Role != ProjectRoleRead {
		t.Fatalf("member roles = %q, %q; want write, read", project.Members[0].Role, project.Members[1].Role)
	}
	if project.Journal[0].Role != ProjectRoleRead {
		t.Fatalf("journal role = %q; want read", project.Journal[0].Role)
	}
	if project.Elements[0].Visibility != VisibilityPublic {
		t.Fatalf("element visibility = %q; want %q", project.Elements[0].Visibility, VisibilityPublic)
	}
	if s.ProjectInvites[0].Role != ProjectRoleWrite {
		t.Fatalf("invite role = %q; want write", s.ProjectInvites[0].Role)
	}
}

func TestCurrentWordsAreNotRenamed(t *testing.T) {
	t.Parallel()

	s := &State{Projects: []Project{{Visibility: VisibilityPublic, Members: []ProjectMember{{Role: ProjectRoleAdmin}}}}}

	if s.renameLegacyWordsLocked() {
		t.Fatal("renameLegacyWordsLocked reported a change on current words")
	}
}
