package agentcmd_test

import (
	"strings"
	"testing"
)

type shownTemplate struct {
	Name    string   `json:"name"`
	Soul    string   `json:"soul"`
	Icon    string   `json:"icon"`
	Tags    []string `json:"tags"`
	Starter bool     `json:"starter"`
}

func TestSoulTemplatesAreTheEightStartingPointsInOrder(t *testing.T) {
	got := decoded[[]shownTemplate](t, newDesk(t).must(t, "soul", "templates", "--json"))
	want := []struct {
		name    string
		icon    string
		starter bool
	}{
		{"Companion", "feather", true},
		{"Reviewer", "git-pull-request", true},
		{"Artist", "image", true},
		{"Blank", "circle-dashed", true},
		{"Reviewer", "", false},
		{"Writer", "", false},
		{"Tester", "", false},
		{"Architect", "", false},
	}
	if len(got) != len(want) {
		t.Fatalf("templates = %d, want %d", len(got), len(want))
	}
	for index := range want {
		if got[index].Name != want[index].name || got[index].Icon != want[index].icon || got[index].Starter != want[index].starter {
			t.Fatalf("template %d = %+v, want name %q icon %q starter %v", index, got[index], want[index].name, want[index].icon, want[index].starter)
		}
	}
}

func TestSoulTemplatesTextListsEachNameAndDescription(t *testing.T) {
	text := newDesk(t).must(t, "soul", "templates")
	if !strings.Contains(text, "Architect: ") || strings.Count(text, "\n") != 8 {
		t.Fatalf("text output = %q, want one line per template", text)
	}
}
