package skilllibrary

import (
	"context"
	"testing"
)

func allowAll(Skill) error {
	return nil
}

func TestASkillCreatedForAPersonIsNotEverShared(t *testing.T) {
	lib, _ := openTemp(t)
	if _, _, err := lib.Create(context.Background(), personSpec(t, "demo"), mustAuthor(t), body("v1"), "", allowAll); err != nil {
		t.Fatal(err)
	}
	got, err := lib.Get("demo")
	if err != nil {
		t.Fatal(err)
	}
	if got.EverShared() {
		t.Fatal("a skill created for a person is marked as ever shared")
	}
}

func TestASkillCreatedForAProjectIsEverShared(t *testing.T) {
	lib, _ := openTemp(t)
	spec := Spec{Name: "demo", Owner: mustOwner(t, OwnerProject, "proj-1"), Source: SourceCreated}
	if _, _, err := lib.Create(context.Background(), spec, mustAuthor(t), body("v1"), "", allowAll); err != nil {
		t.Fatal(err)
	}
	got, err := lib.Get("demo")
	if err != nil {
		t.Fatal(err)
	}
	if !got.EverShared() {
		t.Fatal("a skill created for a project is not marked as ever shared")
	}
}

func TestASkillSharedThenGivenBackToAPersonStaysEverShared(t *testing.T) {
	lib, _ := openTemp(t)
	ctx := context.Background()
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), mustAuthor(t), body("v1"), "", allowAll); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.ChangeOwner(ctx, "demo", mustOwner(t, OwnerOrg, "org-1"), allowAll); err != nil {
		t.Fatal(err)
	}
	back, err := lib.ChangeOwner(ctx, "demo", mustOwner(t, OwnerPerson, "local"), allowAll)
	if err != nil {
		t.Fatal(err)
	}
	if !back.EverShared() {
		t.Fatal("a skill given back to a person lost its ever shared mark")
	}
	got, err := lib.Get("demo")
	if err != nil {
		t.Fatal(err)
	}
	if !got.EverShared() || got.Owner().Kind() != OwnerPerson {
		t.Fatalf("Get = owner %v ever shared %v; want a person owner and ever shared", got.Owner().Kind(), got.EverShared())
	}
}

func TestAPersonToPersonChangeIsNotEverShared(t *testing.T) {
	lib, _ := openTemp(t)
	ctx := context.Background()
	if _, _, err := lib.Create(ctx, personSpec(t, "demo"), mustAuthor(t), body("v1"), "", allowAll); err != nil {
		t.Fatal(err)
	}
	moved, err := lib.ChangeOwner(ctx, "demo", mustOwner(t, OwnerPerson, "other"), allowAll)
	if err != nil {
		t.Fatal(err)
	}
	if moved.EverShared() {
		t.Fatal("a skill given from one person to another is marked as ever shared")
	}
}
