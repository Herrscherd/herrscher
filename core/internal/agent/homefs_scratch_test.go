package agent

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTemporaryFilesLiveUnderTheHerrscherDir(t *testing.T) {
	err := withHome(t.TempDir(), func(home homeFS) error {
		name, err := home.writeTemp([]byte("secret"))
		if err != nil {
			return err
		}
		if !strings.HasPrefix(name, herrscherDir+string(filepath.Separator)) {
			t.Fatalf("temporary file %s is created outside %s", name, herrscherDir)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGenerationSweepsTemporaryLeftovers(t *testing.T) {
	a := profiledAgent(t, "")
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	leftover := filepath.Join(wt, scratchDir, "0123456789abcdef"+tempExt)
	if err := os.WriteFile(leftover, []byte("TOKEN"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(leftover); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the temporary file a cut left behind survived the next generation: %v", err)
	}
}

func TestGenerationRemovesAProviderFileWhoseFootprintCannotBeWritten(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a read-only directory is enforced by unix permissions only, and root writes anywhere")
	}
	a := profiledAgent(t, "")
	wt := t.TempDir()
	herrscher := filepath.Join(wt, herrscherDir)
	if err := os.MkdirAll(filepath.Join(herrscher, "tmp"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(herrscher, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(herrscher, 0o755); err != nil {
			t.Error(err)
		}
	})
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err == nil {
		t.Fatal("a footprint that cannot be written must fail the generation")
	}
	if _, err := os.Stat(filepath.Join(wt, fixtureFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the provider file without its footprint was left behind: %v", err)
	}
	if err := os.Chmod(herrscher, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatalf("the generation after the failed one: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wt, fixtureFile)); err != nil {
		t.Fatalf("the generation after the failed one wrote no provider file: %v", err)
	}
}

func TestRenameFailureNamesAFileInUse(t *testing.T) {
	cause := errors.New("sharing violation")
	inUse, ok := errors.AsType[*FileInUseError](renameFailure(fixtureFile, cause, func(error) bool { return true }))
	if !ok || inUse.Path != fixtureFile {
		t.Fatalf("a locked rename = %v, want FileInUseError for %s", inUse, fixtureFile)
	}
	if err := renameFailure(fixtureFile, cause, func(error) bool { return false }); !errors.Is(err, cause) {
		t.Fatalf("an ordinary rename failure = %v, want the cause unchanged", err)
	}
}

func TestSameTrackedNameFollowsThePlatformCase(t *testing.T) {
	if got := sameTrackedName("MCP.json", "mcp.json"); got != caseInsensitiveNames {
		t.Fatalf("sameTrackedName across case = %v, want %v on %s", got, caseInsensitiveNames, runtime.GOOS)
	}
	if !sameTrackedName("mcp.json", "mcp.json") {
		t.Fatal("the same name must match itself")
	}
	if sameTrackedName("mcp.json", "other.json") {
		t.Fatal("different names must not match")
	}
}

func TestIsTrackedFileMatchesOnlyTheNamedFileInItsDirectory(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"x1.json", "sub/mcp.json"} {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(rel)), []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", "x1.json", "sub/mcp.json")
	runGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "track")
	for path, want := range map[string]bool{
		filepath.Join(dir, "x1.json"):         true,
		filepath.Join(dir, "x[1].json"):       false,
		filepath.Join(dir, "mcp.json"):        false,
		filepath.Join(dir, "sub", "mcp.json"): true,
	} {
		got, err := IsTrackedFile(t.Context(), path)
		if err != nil {
			t.Fatalf("IsTrackedFile(%s): %v", path, err)
		}
		if got != want {
			t.Fatalf("IsTrackedFile(%s) = %v, want %v", path, got, want)
		}
	}
}

func TestIsTrackedFileFollowsThePlatformCase(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "mcp.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "mcp.json")
	runGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "track")
	got, err := IsTrackedFile(t.Context(), filepath.Join(dir, "MCP.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got != caseInsensitiveNames {
		t.Fatalf("IsTrackedFile(MCP.json) = %v on %s, want %v", got, runtime.GOOS, caseInsensitiveNames)
	}
}
