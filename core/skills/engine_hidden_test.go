package skills

import (
	"strings"
	"testing"
)

func TestEngineHiddenSkillIsNotOfferedEvenWithACopyInARoot(t *testing.T) {
	repo := t.TempDir()
	writeSkill(t, repo, "pdf-fill", "name: pdf-fill\ndescription: fill PDFs\n", "FILL THE PDF\n")
	writeSkill(t, repo, "web", "name: web\ndescription: browse\n", "BROWSE\n")
	e := NewEngine([]string{repo})

	e.SetHidden(map[string]bool{"pdf-fill": true})

	menu := e.Menu("", testNotices{}.MenuMore)
	if strings.Contains(menu, "pdf-fill") {
		t.Fatalf("hidden skill must leave the menu:\n%s", menu)
	}
	if !strings.Contains(menu, "web: browse") {
		t.Fatalf("unhidden skill must stay in the menu:\n%s", menu)
	}
	e.Detect("<use-skill>pdf-fill</use-skill>")
	if strings.Contains(e.Expansions(testNotices{}.ExpansionCut), "FILL THE PDF") {
		t.Fatalf("hidden skill must not expand")
	}
}

func TestEngineHiddenSkillReturnsWhenUnhidden(t *testing.T) {
	repo := t.TempDir()
	writeSkill(t, repo, "pdf-fill", "name: pdf-fill\ndescription: fill PDFs\n", "FILL THE PDF\n")
	e := NewEngine([]string{repo})
	e.SetHidden(map[string]bool{"pdf-fill": true})

	e.SetHidden(nil)

	if !strings.Contains(e.Menu("", testNotices{}.MenuMore), "pdf-fill: fill PDFs") {
		t.Fatalf("unhiding must restore the skill:\n%s", e.Menu("", testNotices{}.MenuMore))
	}
}

func TestEngineHiddenSkillIsCutFromAnActiveSet(t *testing.T) {
	repo := t.TempDir()
	writeSkill(t, repo, "pdf-fill", "name: pdf-fill\ndescription: fill PDFs\n", "FILL THE PDF\n")
	e := NewEngine([]string{repo})
	e.Detect("<use-skill>pdf-fill</use-skill>")

	e.SetHidden(map[string]bool{"pdf-fill": true})

	if strings.Contains(e.Expansions(testNotices{}.ExpansionCut), "FILL THE PDF") {
		t.Fatalf("a skill hidden after activation must stop expanding")
	}
}
