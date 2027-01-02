package memorycmd_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	contractsmemory "github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/memory/memorycmd"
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
		`{"id":"agents/bob/api","scope":"agent","kind":"decision","title":"api","date":"2026-12-20","recalls":3,"lastRecalledAt":"2026-12-21T08:00:00Z"},` +
		`{"id":"projects/shop/docs","scope":"project","kind":"project","title":"docs","recalls":0}` +
		`],"total":2,"truncated":false,"globals":1,"recalledToday":{"memories":0,"turns":0}}`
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
	if got := built.must(t, "list", "--limit", "1"); got != `{"memories":[{"id":"agents/bob/api","scope":"agent","kind":"decision","title":"api","date":"2026-12-20"}],"total":2,"truncated":true,"globals":1}` {
		t.Fatalf("list = %s, want the first memory without a count, since none is known", got)
	}
}

func TestAnEmptyListIsAnEmptyArray(t *testing.T) {
	if got := newRig(t, &plainMemory{}).must(t, "list"); got != `{"memories":[],"total":0,"truncated":false,"globals":0}` {
		t.Fatalf("list = %s", got)
	}
}

func TestListWarnsOfAnUnreadableLedgerAndStillLists(t *testing.T) {
	built := newRig(t, shopMemories())
	built.ledger.down = true
	got := built.must(t, "list", "--limit", "1")
	const start = `{"memories":[{"id":"agents/bob/api","scope":"agent","kind":"decision","title":"api","date":"2026-12-20"}],"total":2,"truncated":true,"globals":1,"recallsWarning":"`
	if len(got) <= len(start) || got[:len(start)] != start || !containsPath(got) {
		t.Fatalf("list = %s, want the memory without a count and a warning naming the ledger", got)
	}
}

func TestListGivesTheKindAndTheSummaryOfEachMemoryAndCountsTheGlobals(t *testing.T) {
	held := &plainMemory{found: []contractsmemory.Node{
		{Key: "agents/amy", Kind: contractsmemory.KindDecision, Body: "Use v2 everywhere"},
		{Key: "agents/bob", Kind: contractsmemory.KindDecision, Title: "API", Body: "# API\n\nUse v2"},
	}}
	const want = `{"memories":[` +
		`{"id":"agents/amy","scope":"agent","kind":"decision","title":"Use v2 everywhere"},` +
		`{"id":"agents/bob","scope":"agent","kind":"decision","title":"API","summary":"Use v2"}` +
		`],"total":2,"truncated":false,"globals":2}`
	if got := newRig(t, held).must(t, "list"); got != want {
		t.Fatalf("list = %s\nwant %s", got, want)
	}
}

func TestListReportsTheRecallsOfToday(t *testing.T) {
	held := &plainMemory{found: []contractsmemory.Node{{Key: "agents/amy", Kind: contractsmemory.KindDecision, Title: "amy"}}}
	built := newRig(t, held)
	built.ledger.counts = memory.Counts{
		Counted:  true,
		Memories: map[string]memory.Tally{"agents/amy": {Recalls: 2, Last: time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)}},
		Turns:    []memory.CountedTurn{{ID: "inc/t1", At: time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)}},
	}
	if got := built.must(t, "list"); !strings.Contains(got, `"recalledToday":{"memories":1,"turns":1}`) {
		t.Fatalf("list = %s, want the recalls of today", got)
	}
}

func TestListOmitsTheRecallsOfTodayWhenTheOrchestratorDoesNotCountThem(t *testing.T) {
	built := newRig(t, shopMemories())
	if got := built.must(t, "list"); strings.Contains(got, "recalledToday") {
		t.Fatalf("list = %s, want no recalls of today since none are counted", got)
	}
	built.ledger.down = true
	if got := built.must(t, "list"); strings.Contains(got, "recalledToday") {
		t.Fatalf("list = %s, want no recalls of today with the ledger down", got)
	}
}

func TestShowPrintsTheBodyOfAMemoryAsTextAndAsJSON(t *testing.T) {
	held := &plainMemory{nodes: map[string]contractsmemory.Node{
		"agents/bob": {Key: "agents/bob", Kind: contractsmemory.KindDecision, Title: "API", Body: "Use v2\nand more"},
		"agents/amy": {Key: "agents/amy", Kind: contractsmemory.KindDecision, Body: "Use v2 everywhere"},
	}}
	built := newRig(t, held)
	if got := built.must(t, "show", "--key", "agents/bob"); got != "Use v2\nand more" {
		t.Fatalf("show = %q, want the body as text", got)
	}
	if got := built.must(t, "show", "--key", "agents/bob", "--json"); got != `{"key":"agents/bob","kind":"decision","title":"API","body":"Use v2\nand more"}` {
		t.Fatalf("show --json = %s", got)
	}
	if got := built.must(t, "show", "--key", "agents/amy", "--json"); got != `{"key":"agents/amy","kind":"decision","title":"Use v2 everywhere","body":"Use v2 everywhere"}` {
		t.Fatalf("show --json without a title = %s, want the excerpt of the body as title", got)
	}
}

func TestShowRefusesAKeyWithoutAMemory(t *testing.T) {
	held := &plainMemory{nodes: map[string]contractsmemory.Node{
		"transcripts/t1": {Key: "transcripts/t1", Kind: contractsmemory.KindTranscript, Body: "raw words"},
		"skills/greet":   {Key: "skills/greet", Kind: contractsmemory.KindSkill, Body: "steps"},
	}}
	built := newRig(t, held)
	for _, key := range []string{"transcripts/t1", "skills/greet", "agents/invented"} {
		if _, err := built.run(t.Context(), "show", "--key", key); !errors.Is(err, memory.ErrNoMemory) {
			t.Fatalf("show %s = %v, want ErrNoMemory", key, err)
		}
	}
}

func TestShowIsRefusedToACallerTheMemoryIsClosedTo(t *testing.T) {
	held := &plainMemory{nodes: map[string]contractsmemory.Node{"agents/bob": {Key: "agents/bob", Kind: contractsmemory.KindDecision, Body: "x"}}}
	built := newRig(t, held, func(needs *memorycmd.Needs) {
		needs.MayRead = func(context.Context) error { return errClosedMemory }
	})
	if _, err := built.run(t.Context(), "show", "--key", "agents/bob"); !errors.Is(err, errClosedMemory) {
		t.Fatalf("show = %v, want the refusal of the memory", err)
	}
}

func TestShowThenRecordRestoresTheSameMemory(t *testing.T) {
	original := contractsmemory.Node{Key: "agents/bob", Kind: contractsmemory.KindDecision, Title: "API", Body: "Use v2\n\nand more"}
	held := &plainMemory{nodes: map[string]contractsmemory.Node{original.Key: original}}
	built := newRig(t, held)
	var shown struct {
		Key   string `json:"key"`
		Kind  string `json:"kind"`
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if err := json.Unmarshal([]byte(built.must(t, "show", "--key", original.Key, "--json")), &shown); err != nil {
		t.Fatalf("show --json is not JSON: %v", err)
	}
	built.must(t, "record", "--key", shown.Key, "--kind", shown.Kind, "--title", shown.Title, "--body", shown.Body)
	if len(held.recorded) != 1 || held.recorded[0].Key != original.Key || held.recorded[0].Kind != original.Kind || held.recorded[0].Title != original.Title || held.recorded[0].Body != original.Body {
		t.Fatalf("recorded = %+v, want the memory as it was shown", held.recorded)
	}
}
