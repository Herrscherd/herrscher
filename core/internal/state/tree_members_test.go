package state

import (
	"slices"
	"testing"
)

func memberNames(all []Session, name string) []string {
	members := TreeMembers(all, name)
	names := make([]string, len(members))
	for idx := range members {
		names[idx] = members[idx].Name
	}
	return names
}

func TestTreeMembersAreTheWholeTreeWhicheverSessionIsAsked(t *testing.T) {
	all := []Session{
		{Name: "lead"},
		{Name: "first", Parent: "lead"},
		{Name: "other"},
		{Name: "second", Parent: "lead"},
		{Name: "deep", Parent: "first"},
	}
	want := []string{"lead", "first", "deep", "second"}
	for _, asked := range []string{"lead", "first", "deep"} {
		if got := memberNames(all, asked); !slices.Equal(got, want) {
			t.Errorf("tree of %s = %v, want %v", asked, got, want)
		}
	}
	if got := memberNames(all, "other"); !slices.Equal(got, []string{"other"}) {
		t.Errorf("tree of a session alone = %v, want itself", got)
	}
}

func TestTreeMembersOfAnOrphanStartAtIt(t *testing.T) {
	all := []Session{{Name: "orphan", Parent: "gone"}, {Name: "child", Parent: "orphan"}, {Name: "sibling", Parent: "gone"}}
	if got := memberNames(all, "child"); !slices.Equal(got, []string{"orphan", "child"}) {
		t.Fatalf("tree of an orphan = %v, want it and its child", got)
	}
}

func TestTreeMembersHoldEachSessionOnceInACycle(t *testing.T) {
	all := []Session{{Name: "a", Parent: "b"}, {Name: "b", Parent: "a"}}
	got := memberNames(all, "a")
	slices.Sort(got)
	if !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("tree of a cycle = %v, want each session once", got)
	}
}

func TestTreeMembersOfAnUnknownSessionAreNone(t *testing.T) {
	if got := memberNames([]Session{{Name: "alone"}}, "ghost"); len(got) != 0 {
		t.Fatalf("tree of an unknown session = %v, want none", got)
	}
}
