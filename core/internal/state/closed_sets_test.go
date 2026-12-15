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
