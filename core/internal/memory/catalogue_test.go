package memory_test

import (
	"strings"
	"testing"

	contractsmemory "github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/internal/memory"
)

const longestExcerpt = 120

func TestTheCatalogueKeepsTheMemoriesOfAgentsAndProjectsInKeyOrder(t *testing.T) {
	entries := memory.Catalogue([]contractsmemory.Node{
		{Key: "projects/shop/api", Kind: contractsmemory.KindProject, Title: "api"},
		{Key: "agents/bob/notes/tone", Kind: contractsmemory.KindDecision, Title: "tone"},
		{Key: "agents/bob/skills/greet", Kind: contractsmemory.KindSkill, Title: "greet"},
		{Key: "orgs/acme", Kind: contractsmemory.KindOrganization, Title: "acme"},
		{Key: "projects/shop/raw", Kind: contractsmemory.KindTranscript, Title: "raw"},
	})
	shown := make([]string, 0, len(entries))
	for _, entry := range entries {
		shown = append(shown, entry.Key+"="+string(entry.Scope))
	}
	if got := strings.Join(shown, ","); got != "agents/bob/notes/tone=agent,projects/shop/api=project" {
		t.Fatalf("catalogue = %s", got)
	}
}

func TestAMemoryWithoutATitleShowsAnExcerptOfItsBody(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{name: "blanks are collapsed", body: "  premier\n\tsecond  ", want: "premier second"},
		{name: "a long body is cut", body: "premier " + strings.Repeat("a", longestExcerpt), want: "premier " + strings.Repeat("a", longestExcerpt-len("premier "))},
		{name: "a letter of several bytes counts once", body: strings.Repeat("é", longestExcerpt+10), want: strings.Repeat("é", longestExcerpt)},
		{name: "an empty body stays empty", body: " \n", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			node := contractsmemory.Node{Key: "agents/a", Kind: contractsmemory.KindDecision, Body: tc.body, Meta: map[string]string{contractsmemory.MetaLastSeen: "2026-12-20"}}
			entries := memory.Catalogue([]contractsmemory.Node{node})
			if len(entries) != 1 || entries[0].Title != tc.want || entries[0].Date != "2026-12-20" {
				t.Fatalf("entries = %+v, want the title %q and the last seen date", entries, tc.want)
			}
		})
	}
}

func TestTheCountOfAnAgentLeavesOutItsNeighbours(t *testing.T) {
	held := &readOnlyMemory{found: []contractsmemory.Node{
		{Key: "agents/bob", Kind: contractsmemory.KindDecision},
		{Key: "agents/bob/notes/tone", Kind: contractsmemory.KindDecision},
		{Key: "agents/bobby/notes/tone", Kind: contractsmemory.KindDecision},
		{Key: "agents/bob/skills/greet", Kind: contractsmemory.KindSkill},
		{Key: "projects/bob", Kind: contractsmemory.KindProject},
	}}
	count, err := memory.CountOfAgent(t.Context(), held, "bob")
	if err != nil || count != 2 {
		t.Fatalf("count = %d, %v, want the two memories of bob", count, err)
	}
}

func TestASummaryIsTheBodyUnlessItRepeatsTheTitle(t *testing.T) {
	cases := []struct {
		name  string
		title string
		body  string
		want  string
	}{
		{name: "the body follows a title", title: "API", body: "Use v2 everywhere", want: "Use v2 everywhere"},
		{name: "a heading repeating the title is left out", title: "API", body: "# API\n\nUse v2", want: "Use v2"},
		{name: "another heading stays", title: "API", body: "# Other\n\nUse v2", want: "# Other Use v2"},
		{name: "a body repeating the title adds nothing", title: "API", body: "API", want: ""},
		{name: "a heading alone adds nothing", title: "API", body: "# API", want: ""},
		{name: "a title taken from the body is not repeated", title: "", body: "premier second", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			node := contractsmemory.Node{Key: "agents/a", Kind: contractsmemory.KindDecision, Title: tc.title, Body: tc.body}
			entries := memory.Catalogue([]contractsmemory.Node{node})
			if len(entries) != 1 || entries[0].Summary != tc.want || entries[0].Kind != contractsmemory.KindDecision {
				t.Fatalf("entries = %+v, want the summary %q and the kind decision", entries, tc.want)
			}
		})
	}
}
