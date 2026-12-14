package manage

import (
	"flag"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestEverySetupCategoryIsDerivedFromTheTable(t *testing.T) {
	names := categories()
	want := []string{"gateway", "backend", "memory", "orchestrator", "extractor", "skills", "compactor"}
	if !slices.Equal(names, want) {
		t.Fatalf("categories() = %v, want %v", names, want)
	}
	for _, group := range setupCategories() {
		if !slices.Contains(names, group.category) {
			t.Fatalf("category %q missing from categories()", group.category)
		}
		if moduleSub(group.category) != group.sub {
			t.Fatalf("moduleSub(%q) = %q, want the table's %q", group.category, moduleSub(group.category), group.sub)
		}
		if group.title == "" || group.sub == "" {
			t.Fatalf("category %q has no title or sub line", group.category)
		}
	}
}

func TestModuleSubOfAnUnknownCategoryFallsBackToTheHub(t *testing.T) {
	if got := moduleSub("unknown"); got != clitext.SetupHubSub {
		t.Fatalf("moduleSub(unknown) = %q, want the hub sub line %q", got, clitext.SetupHubSub)
	}
}

func TestEverySetupCategoryIsAStackFlag(t *testing.T) {
	for _, cat := range categories() {
		flags := flag.NewFlagSet("setup", flag.ContinueOnError)
		flags.String(cat, "", "")
		if err := flags.Parse([]string{"-" + cat + "=x"}); err != nil {
			t.Fatal(err)
		}
		if !stackFlagsSet(flags) {
			t.Fatalf("stackFlagsSet ignores the %q flag", cat)
		}
	}
}
