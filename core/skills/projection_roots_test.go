package skills

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestEngineMenuPrefersTheProjectedCopyOverALocalOne(t *testing.T) {
	projection := t.TempDir()
	local := t.TempDir()
	writeSkill(t, filepath.Join(projection, ".testbackend", "skills"), "pdf-fill", "name: pdf-fill\ndescription: from the library\n", "LIBRARY\n")
	writeSkill(t, filepath.Join(local, ".testbackend", "skills"), "pdf-fill", "name: pdf-fill\ndescription: from the repo\n", "REPO\n")
	roots := append(ProjectionRoots(projection), Roots(local, nil)...)
	if roots[0] != filepath.Join(projection, ".testbackend", "skills") {
		t.Fatalf("first root = %q, want the projected skills directory", roots[0])
	}
	menu := NewEngine(roots).Menu("", testNotices{}.MenuMore)
	if !strings.Contains(menu, "pdf-fill: from the library") || strings.Contains(menu, "from the repo") {
		t.Fatalf("menu must offer the library copy and not the repo copy:\n%s", menu)
	}
}

func TestSkillRootsOrder(t *testing.T) {
	roots := Roots("/work/repo", []string{"/opt/x"})
	if roots[0] != filepath.Join(string(filepath.Separator), "work", "repo", ".testbackend", "skills") {
		t.Fatalf("workspace root must come first, got %v", roots)
	}
	if roots[len(roots)-1] != "/opt/x" {
		t.Fatalf("extra roots must come last, got %v", roots)
	}
}
