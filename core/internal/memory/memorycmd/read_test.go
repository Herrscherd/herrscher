package memorycmd_test

import (
	"slices"
	"testing"
	"time"

	contractsmemory "github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/internal/memory"
)

func TestSearchShowsOneMemoryPerLine(t *testing.T) {
	held := &plainMemory{found: []contractsmemory.Node{
		{Key: "facts/a", Kind: contractsmemory.KindDecision, Title: "First"},
		{Key: "facts/b", Kind: contractsmemory.KindRepo, Title: "Second"},
	}}
	built := newRig(t, held)
	if got := built.must(t, "search", "--text", "x"); got != "facts/a\t[decision]\tFirst\nfacts/b\t[repo]\tSecond" {
		t.Fatalf("search = %q", got)
	}
	if held.query.Text != "x" || !held.query.Ranked || held.query.Limit != 10 || held.query.IncludeRaw {
		t.Fatalf("query = %+v, want a ranked search of 10 without the raw memories", held.query)
	}
	built.must(t, "search", "--text", "x", "--raw", "--limit", "3")
	if held.query.Limit != 3 || !held.query.IncludeRaw {
		t.Fatalf("query = %+v, want 3 with the raw memories", held.query)
	}
	held.found = nil
	if got := built.must(t, "search", "--text", "x"); got == "" {
		t.Fatal("an empty search says nothing")
	}
}

func TestLocateShowsTheLinkBeforeTheFile(t *testing.T) {
	cases := []struct {
		name  string
		place contractsmemory.Location
		want  string
	}{
		{name: "a link", place: contractsmemory.Location{File: "file:///a.md", Link: "https://notes/a"}, want: "https://notes/a"},
		{name: "a file alone", place: contractsmemory.Location{File: "file:///a.md"}, want: "file:///a.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := newRig(t, &fullMemory{place: tc.place}).must(t, "locate", "--key", "facts/a"); got != tc.want {
				t.Fatalf("locate = %q, want %q", got, tc.want)
			}
		})
	}
}

func shopMemories() *plainMemory {
	return &plainMemory{found: []contractsmemory.Node{
		{Key: "projects/shop/docs", Kind: contractsmemory.KindProject, Title: "docs"},
		{Key: "orgs/acme", Kind: contractsmemory.KindOrganization, Title: "acme"},
		{Key: "agents/bob/api", Kind: contractsmemory.KindDecision, Title: "api", Meta: map[string]string{contractsmemory.MetaLastSeen: "2026-12-20"}},
	}}
}

func TestListCarriesTheRecallsOfEachMemory(t *testing.T) {
	held := shopMemories()
	built := newRig(t, held)
	built.ledger.counts = memory.Counts{Counted: true, Memories: map[string]memory.Tally{
		"agents/bob/api": {Recalls: 3, Last: time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)},
	}}
	const want = `{"memories":[` +
		`{"id":"agents/bob/api","scope":"agent","title":"api","date":"2026-12-20","recalls":3,"lastRecalledAt":"2026-12-21T08:00:00Z"},` +
		`{"id":"projects/shop/docs","scope":"project","title":"docs","recalls":0}` +
		`],"total":2,"truncated":false}`
	for _, argv := range [][]string{{"list"}, {"list", "--json"}} {
		if got := built.must(t, argv...); got != want {
			t.Fatalf("%v = %s\nwant %s", argv, got, want)
		}
	}
	if held.query.Limit != 0 || !slices.Equal(held.query.Kinds, memory.Kinds()) {
		t.Fatalf("query = %+v, want every memory kind and no limit, since the list is cut once filtered", held.query)
	}
}

func TestListSaysWhenItsLimitCutsIt(t *testing.T) {
	built := newRig(t, shopMemories())
	if got := built.must(t, "list", "--limit", "1"); got != `{"memories":[{"id":"agents/bob/api","scope":"agent","title":"api","date":"2026-12-20"}],"total":2,"truncated":true}` {
		t.Fatalf("list = %s, want the first memory without a count, since none is known", got)
	}
}

func TestAnEmptyListIsAnEmptyArray(t *testing.T) {
	if got := newRig(t, &plainMemory{}).must(t, "list"); got != `{"memories":[],"total":0,"truncated":false}` {
		t.Fatalf("list = %s", got)
	}
}

func TestListWarnsOfAnUnreadableLedgerAndStillLists(t *testing.T) {
	built := newRig(t, shopMemories())
	built.ledger.down = true
	got := built.must(t, "list", "--limit", "1")
	const start = `{"memories":[{"id":"agents/bob/api","scope":"agent","title":"api","date":"2026-12-20"}],"total":2,"truncated":true,"recallsWarning":"`
	if len(got) <= len(start) || got[:len(start)] != start || !containsPath(got) {
		t.Fatalf("list = %s, want the memory without a count and a warning naming the ledger", got)
	}
}
