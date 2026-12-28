// Package skilltest fills a skill library for the tests of the packages that read it.
package skilltest

import (
	"testing"
	"testing/fstest"

	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

const localAuthor = "local"

// Create adds to the library in libraryDir a skill named name that the local person owns.
func Create(t *testing.T, libraryDir, name string) {
	t.Helper()
	CreateOwned(t, libraryDir, name, skilllibrary.OwnerPerson, localAuthor)
}

// CreateOwned adds to the library in libraryDir a skill named name, written by the local person and owned by the kind and the identifier given.
func CreateOwned(t *testing.T, libraryDir, name string, kind skilllibrary.OwnerKind, ownerID string) {
	t.Helper()
	author, err := skilllibrary.NewAuthor(localAuthor)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := skilllibrary.NewOwner(kind, ownerID)
	if err != nil {
		t.Fatal(err)
	}
	content := fstest.MapFS{"SKILL.md": {Data: []byte("---\nname: " + name + "\ndescription: " + name + " skill\n---\nbody\n")}}
	spec := skilllibrary.Spec{Name: name, Owner: owner, Source: skilllibrary.SourceCreated}
	if _, _, err := skilllibrary.Open(libraryDir, nil).Create(t.Context(), spec, author, content, "", nil); err != nil {
		t.Fatal(err)
	}
}
