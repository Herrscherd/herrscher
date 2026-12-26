package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRefreshPicksUpAnEditedDescription(t *testing.T) {
	root := t.TempDir()
	writeSkill(t, root, "one", "name: one\ndescription: first\n", "ONE\n")
	e := NewEngine([]string{root})

	writeSkill(t, root, "one", "name: one\ndescription: second, and longer\n", "ONE\n")
	e.Refresh()

	if got := e.Menu("", testNotices{}.MenuMore); !strings.Contains(got, "second, and longer") {
		t.Fatalf("menu kept the stale description:\n%s", got)
	}
}

func TestRefreshPicksUpAnEditedBody(t *testing.T) {
	root := t.TempDir()
	writeSkill(t, root, "one", "name: one\ndescription: first\n", "OLD BODY\n")
	e := NewEngine([]string{root})
	e.Detect("<use-skill>one</use-skill>")
	if got := e.Expansions(testNotices{}.ExpansionCut); !strings.Contains(got, "OLD BODY") {
		t.Fatalf("expansion did not carry the body:\n%s", got)
	}

	writeSkill(t, root, "one", "name: one\ndescription: first\n", "NEW BODY, rewritten\n")
	e.Refresh()

	got := e.Expansions(testNotices{}.ExpansionCut)
	if strings.Contains(got, "OLD BODY") || !strings.Contains(got, "NEW BODY") {
		t.Fatalf("expansion served the cached body after an edit:\n%s", got)
	}
}

func TestRefreshPicksUpASameSizeEdit(t *testing.T) {
	root := t.TempDir()
	writeSkill(t, root, "one", "name: one\ndescription: aaa\n", "BODY A\n")
	e := NewEngine([]string{root})
	e.Detect("<use-skill>one</use-skill>")
	_ = e.Expansions(testNotices{}.ExpansionCut)

	writeSkill(t, root, "one", "name: one\ndescription: bbb\n", "BODY B\n")
	e.Refresh()

	if got := e.Menu("", testNotices{}.MenuMore); !strings.Contains(got, "bbb") {
		t.Fatalf("menu kept the stale description:\n%s", got)
	}
	if got := e.Expansions(testNotices{}.ExpansionCut); !strings.Contains(got, "BODY B") {
		t.Fatalf("expansion kept the stale body:\n%s", got)
	}
}

func TestRefreshForgetsARemovedSkill(t *testing.T) {
	root := t.TempDir()
	writeSkill(t, root, "one", "name: one\ndescription: first\n", "GONE SOON\n")
	e := NewEngine([]string{root})
	e.Detect("<use-skill>one</use-skill>")
	_ = e.Expansions(testNotices{}.ExpansionCut)

	if err := os.RemoveAll(filepath.Join(root, "one")); err != nil {
		t.Fatal(err)
	}
	e.Refresh()

	if len(e.bodies) != 0 {
		t.Fatalf("body cache kept %d entries for a skill that no longer exists", len(e.bodies))
	}
	if got := e.Expansions(testNotices{}.ExpansionCut); got != "" {
		t.Fatalf("expansion still carries a removed skill:\n%s", got)
	}
}

func TestRefreshDoesNotRereadAnUnchangedSkill(t *testing.T) {
	root := t.TempDir()
	writeSkill(t, root, "one", "name: one\ndescription: first\n", "ONE\n")
	e := NewEngine([]string{root})

	_, reread := discover(e.roots, e.byPath)
	if len(reread) != 0 {
		t.Fatalf("an unchanged SKILL.md was read again: %v", reread)
	}
}
