package projects_test

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestClosedSetsParseEveryValueAndRefuseUnknown(t *testing.T) {
	for _, role := range projects.Roles() {
		got, err := projects.ParseRole(string(role))
		if err != nil || got != role {
			t.Fatalf("ParseRole(%q) = %q, %v; want %q", role, got, err, role)
		}
	}
	if _, err := projects.ParseRole("owner"); !errors.Is(err, projects.ErrUnknownRole) {
		t.Fatalf("ParseRole(owner) err = %v; want ErrUnknownRole", err)
	}

	for _, visibility := range projects.Visibilities() {
		got, err := projects.ParseVisibility(string(visibility))
		if err != nil || got != visibility {
			t.Fatalf("ParseVisibility(%q) = %q, %v; want %q", visibility, got, err, visibility)
		}
	}

	for _, kind := range projects.ElementKinds() {
		got, err := projects.ParseElementKind(string(kind))
		if err != nil || got != kind {
			t.Fatalf("ParseElementKind(%q) = %q, %v; want %q", kind, got, err, kind)
		}
	}
	if _, err := projects.ParseElementKind("pipeline"); !errors.Is(err, projects.ErrUnknownElementKind) {
		t.Fatalf("ParseElementKind(pipeline) err = %v; want ErrUnknownElementKind", err)
	}
}
