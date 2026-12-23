package manage

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestEverySetupCategoryIsDerivedFromTheTable(t *testing.T) {
	names := categories()
	var titled []string
	for _, group := range setupCategories() {
		titled = append(titled, group.category)
		if moduleSub(group.category) != group.sub {
			t.Fatalf("moduleSub(%q) = %q, want the table's %q", group.category, moduleSub(group.category), group.sub)
		}
		if group.title == "" || group.sub == "" {
			t.Fatalf("category %q has no title or sub line", group.category)
		}
	}
	if !slices.Equal(names, titled) {
		t.Fatalf("setup run takes the categories %v, the setup table lists %v", names, titled)
	}
}

func TestModuleSubOfAnUnknownCategoryFallsBackToTheHub(t *testing.T) {
	if got := moduleSub("unknown"); got != clitext.SetupHubSub {
		t.Fatalf("moduleSub(unknown) = %q, want the hub sub line %q", got, clitext.SetupHubSub)
	}
}

func TestEverySetupCategoryIsAStackFlag(t *testing.T) {
	for _, cat := range categories() {
		if !stackFlagsSet(inputWith(nil, cat, "x")) {
			t.Fatalf("stackFlagsSet ignores the %q flag", cat)
		}
	}
}
