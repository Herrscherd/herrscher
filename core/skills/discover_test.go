package skills

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeSkill(t *testing.T, root, name, front, body string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\n" + front + "---\n" + body
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverParsesAndDedupes(t *testing.T) {
	repo := t.TempDir()
	global := t.TempDir()
	writeSkill(t, repo, "pdf-fill", "name: pdf-fill\ndescription: fill PDFs\n", "step one\n")
	writeSkill(t, global, "pdf-fill", "name: pdf-fill\ndescription: GLOBAL loses\n", "x\n")
	writeSkill(t, global, "web", "name: web\ndescription: browse\n", "y\n")
	writeSkill(t, repo, "broken", "no-frontmatter-here\n", "z\n")

	got := Discover([]string{repo, global})
	if len(got) != 2 {
		t.Fatalf("want 2 skills (deduped, malformed skipped), got %d: %+v", len(got), got)
	}
	byName := make(map[string]Skill)
	for _, s := range got {
		byName[s.Name] = s
	}
	if byName["pdf-fill"].Description != "fill PDFs" {
		t.Fatalf("repo root must win de-dup, got %q", byName["pdf-fill"].Description)
	}
	body, err := byName["pdf-fill"].Body()
	if err != nil || body != "step one\n" {
		t.Fatalf("Body() = %q, %v", body, err)
	}
	if _, ok := byName["web"]; !ok {
		t.Fatalf("global-only skill missing: %+v", byName)
	}
}

func TestDiscoverMissingRootIsSkipped(t *testing.T) {
	got := Discover([]string{filepath.Join(t.TempDir(), "does-not-exist")})
	if len(got) != 0 {
		t.Fatalf("missing root should yield no skills, got %+v", got)
	}
}

func TestDiscoveredSkillCarriesItsDescription(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "playbook")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: playbook\ndescription: a playbook the menu shows\n---\nsteps\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Discover([]string{root})
	if len(got) != 1 || got[0].Name != "playbook" || got[0].Description != "a playbook the menu shows" {
		t.Fatalf("discovered %+v, want the playbook with its description", got)
	}
}

func TestDiscoverReturnsSkillsSortedByName(t *testing.T) {
	root := t.TempDir()
	writeSkill(t, root, "a-dir", "name: zeta\ndescription: last\n", "x\n")
	writeSkill(t, root, "b-dir", "name: alpha\ndescription: first\n", "x\n")
	writeSkill(t, root, "c-dir", "name: mid\ndescription: middle\n", "x\n")

	got := Discover([]string{root})

	names := make([]string, 0, len(got))
	for _, skill := range got {
		names = append(names, skill.Name)
	}
	if want := []string{"alpha", "mid", "zeta"}; !slices.Equal(names, want) {
		t.Fatalf("Discover names = %v, want %v", names, want)
	}
}

func TestDiscoverReadsTheVersionFromFrontmatter(t *testing.T) {
	cases := []struct {
		name  string
		front string
		want  string
	}{
		{"declared", "name: rust-book\nversion: 14\n", "14"},
		{"absent", "name: rust-book\n", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeSkill(t, root, "rust-book", tc.front, "body\n")
			got := Discover([]string{root})
			if len(got) != 1 || got[0].Version != tc.want {
				t.Fatalf("discovered %+v, want version %q", got, tc.want)
			}
		})
	}
}

func TestRetainedKeepsTheFirstOfEachName(t *testing.T) {
	got := Retained([]string{"deploy", "ship", "deploy", "ship", "lint"})
	want := []bool{true, true, false, false, true}
	if !slices.Equal(got, want) {
		t.Fatalf("Retained = %v, want %v", got, want)
	}
}

func TestDiscoverSkipsUnclosedFrontmatter(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "open")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: open\ndescription: never closed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Discover([]string{root}); len(got) != 0 {
		t.Fatalf("unclosed frontmatter must be skipped, got %+v", got)
	}
}
