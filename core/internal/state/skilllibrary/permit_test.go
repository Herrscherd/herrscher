package skilllibrary

import (
	"testing"
)

func TestAddVersionAsksThePermitForTheOwnerItFindsAtWriteTime(t *testing.T) {
	lib, _ := openTemp(t)
	ctx := t.Context()
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), mustAuthor(t), body("one"), ""); err != nil {
		t.Fatal(err)
	}
	read, err := lib.Get("demo")
	if err != nil {
		t.Fatal(err)
	}
	moved := mustOwner(t, OwnerPerson, "other")
	if _, err = lib.ChangeOwner(ctx, "demo", moved, func(Skill) error { return nil }); err != nil {
		t.Fatal(err)
	}
	var seen Owner
	_, _, err = lib.AddVersion(ctx, "demo", read.Current().Number, mustAuthor(t), body("two"), "", func(current Skill) error {
		seen = current.Owner()
		return ErrUnknownSkill
	})
	if err == nil {
		t.Fatal("a refusing permit let the version through")
	}
	if seen != moved || seen == read.Owner() {
		t.Fatalf("the permit saw owner %v, want the owner set after the read (%v), not the one read first (%v)", seen, moved, read.Owner())
	}
	after, err := lib.Get("demo")
	if err != nil {
		t.Fatal(err)
	}
	if after.Current().Number != 1 {
		t.Fatalf("a refused version left version %d", after.Current().Number)
	}
}
