package skilllibrary

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/internal/filelock"
)

func TestAddVersionAsksThePermitForTheOwnerItFindsAtWriteTime(t *testing.T) {
	lib, _ := openTemp(t)
	ctx := t.Context()
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), mustAuthor(t), body("one"), "", nil); err != nil {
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

func TestCreateAsksThePermitForTheTargetOwnerAndWritesNothingWhenItRefuses(t *testing.T) {
	lib, _ := openTemp(t)
	gone := errors.New("organisation gone")
	target := mustOwner(t, OwnerOrg, "acme")
	spec := Spec{Name: "demo", Owner: target, Source: SourceCreated}
	var seen Owner
	_, _, err := lib.Create(t.Context(), spec, mustAuthor(t), body("one"), "", func(current Skill) error {
		seen = current.Owner()
		return gone
	})
	if !errors.Is(err, gone) {
		t.Fatalf("a refusing permit let the skill be created: %v", err)
	}
	if seen != target {
		t.Fatalf("the permit saw owner %v, want the target owner %v", seen, target)
	}
	if _, err := lib.Get("demo"); !errors.Is(err, ErrUnknownSkill) {
		t.Fatalf("a refused creation left a skill behind: %v", err)
	}
}

func TestCreateEvaluatesThePermitWhileTheLibraryLockIsHeld(t *testing.T) {
	lib, dir := openTemp(t)
	other := Open(dir, testClock)
	ctx := t.Context()
	owner := mustOwner(t, OwnerPerson, "local")
	read := make(chan bool, 1)
	var lockFree bool
	permit := func(Skill) error {
		lockFree = lockIsFree(t, dir)
		go func() {
			var owned bool
			err := other.HoldingsOf(ctx, owner, func(h Holdings) error {
				owned = h.Owned()
				return nil
			})
			read <- owned && err == nil
		}()
		return nil
	}
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), mustAuthor(t), body("one"), "", permit); err != nil {
		t.Fatal(err)
	}
	if lockFree {
		t.Fatal("the permit ran while the library lock was free")
	}
	if !<-read {
		t.Fatal("a holdings read from another instance did not see the skill created under the permit")
	}
}

func lockIsFree(t *testing.T, dir string) bool {
	t.Helper()
	file, err := os.OpenFile(filepath.Join(dir, lockFile), os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	free, err := filelock.TryLock(file)
	if err != nil {
		t.Fatal(err)
	}
	return free
}
