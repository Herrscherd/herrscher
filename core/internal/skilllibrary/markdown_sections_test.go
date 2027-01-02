package skilllibrary

import (
	"slices"
	"testing"
)

func sectionOfChange(file, before, after string) string {
	ops, _ := lineOps(before, after)
	return changeSection(file, ops, before, after)
}

func TestARemovedLineTakesItsSectionFromTheTextBeforeIt(t *testing.T) {
	got := sectionOfChange("SKILL.md", "# Intro\ntext\n## Usage\nold line\n", "# Intro\ntext\n## Usage\nnew line\n")
	if got != "Usage" {
		t.Fatalf("section = %q, want Usage", got)
	}
}

func TestAnAddedLineTakesItsSectionFromTheProposedText(t *testing.T) {
	got := sectionOfChange("notes.md", "plain\n", "plain\n## Added part\nnew\n")
	if got != "Added part" {
		t.Fatalf("section = %q, want Added part", got)
	}
}

func TestAHashInAFencedBlockIsNotASection(t *testing.T) {
	got := sectionOfChange("SKILL.md", "plain\n```\n# not a title\n```\nold\n", "plain\n```\n# not a title\n```\nnew\n")
	if got != "" {
		t.Fatalf("section = %q, want none", got)
	}
}

func TestAHashInTheFrontmatterIsNotASection(t *testing.T) {
	titles := markdownSections([]string{"---", "# not a title", "---", "# Real", "changed"})
	if !slices.Equal(titles, []string{"", "", "", "Real", "Real"}) {
		t.Fatalf("titles = %q, want only Real after the frontmatter", titles)
	}
}

func TestAChangeWithoutAnyHeadingHasNoSection(t *testing.T) {
	if got := sectionOfChange("SKILL.md", "plain\nold\n", "plain\nnew\n"); got != "" {
		t.Fatalf("section = %q, want none", got)
	}
}

func TestANonMarkdownFileHasNoSection(t *testing.T) {
	if got := sectionOfChange("scripts/run.sh", "# Usage\nold\n", "# Usage\nnew\n"); got != "" {
		t.Fatalf("section = %q, want none for a script", got)
	}
}

func TestAChangedHeadingLineItselfIsItsOwnSection(t *testing.T) {
	got := sectionOfChange("SKILL.md", "## Old title\n", "## New title\n")
	if got != "New title" {
		t.Fatalf("section = %q, want the heading the line now holds", got)
	}
}
