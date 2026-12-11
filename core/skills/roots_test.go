package skills

import (
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestRootsPutRepoLearnedGlobalThenExtra(t *testing.T) {
	cwd := filepath.Join(string(filepath.Separator), "work", "repo")
	roots := Roots(cwd, []string{"/opt/x"})
	if roots[0] != filepath.Join(cwd, ".testbackend", "skills") {
		t.Fatalf("the repository skills must come first, got %v", roots)
	}
	if roots[1] != LearnedRoots(cwd)[0] {
		t.Fatalf("the learned root must come second, got %v", roots)
	}
	if roots[len(roots)-1] != "/opt/x" {
		t.Fatalf("extra roots must come last, got %v", roots)
	}
}

func TestRootsWithoutHomeOmitTheGlobalRoot(t *testing.T) {
	t.Setenv("HOME", "")
	if _, err := os.UserHomeDir(); err == nil {
		t.Skip("the home directory resolves without $HOME on this platform")
	}
	roots := Roots("/work/repo", nil)
	if len(roots) != 2 {
		t.Fatalf("without a home directory the roots are the repository and the learned root only, got %v", roots)
	}
}

func TestLearnedRootsFallBackToTheHostsOwnDirectory(t *testing.T) {
	registered := contracts.Default
	t.Cleanup(func() { contracts.Default = registered })
	contracts.Default = contracts.Registry{}
	want := filepath.Join(LearnedHome("/work/repo"), "skills")
	if got := LearnedRoots("/work/repo"); len(got) != 1 || got[0] != want {
		t.Fatalf("LearnedRoots without a declared skills directory = %v, want %s alone", got, want)
	}
}

func TestLinkedLearnedDirFindsALinkAtEveryLevelOfTheProjection(t *testing.T) {
	plain := t.TempDir()
	root := LearnedRoots(plain)[0]
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := LinkedLearnedDir(plain); got != "" {
		t.Fatalf("linked directory = %q, want none in plain directories", got)
	}
	for linked := root; linked != plain; linked = filepath.Dir(linked) {
		if err := os.RemoveAll(linked); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(t.TempDir(), linked); err != nil {
			t.Skipf("this platform refuses a symbolic link: %v", err)
		}
		if got := LinkedLearnedDir(plain); got != linked {
			t.Fatalf("linked directory = %q, want %q", got, linked)
		}
	}
}
