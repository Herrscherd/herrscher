package sessionmove

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func isolateGit(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "fixture")
	t.Setenv("GIT_AUTHOR_EMAIL", "fixture@localhost")
	t.Setenv("GIT_COMMITTER_NAME", "fixture")
	t.Setenv("GIT_COMMITTER_EMAIL", "fixture@localhost")
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fixtureRepo(t *testing.T) string {
	t.Helper()
	isolateGit(t)
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "work")
	write(t, filepath.Join(dir, "tracked.txt"), "base\n")
	write(t, filepath.Join(dir, "gone.txt"), "to delete\n")
	write(t, filepath.Join(dir, ".gitignore"), "ignored.log\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base")
	write(t, filepath.Join(dir, "tracked.txt"), "base\nunpushed commit\n")
	git(t, dir, "commit", "-q", "-am", "unpushed")
	write(t, filepath.Join(dir, "tracked.txt"), "base\nunpushed commit\nstaged\n")
	git(t, dir, "add", "tracked.txt")
	write(t, filepath.Join(dir, "tracked.txt"), "base\nunpushed commit\nstaged\nunstaged\n")
	write(t, filepath.Join(dir, "untracked.txt"), "new file\n")
	write(t, filepath.Join(dir, "nested", "deep.txt"), "deep\n")
	write(t, filepath.Join(dir, "ignored.log"), "noise\n")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func emptyTarget(t *testing.T) string {
	t.Helper()
	isolateGit(t)
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "work")
	return dir
}

func headOrNone(t *testing.T, dir string) string {
	t.Helper()
	cmd := exec.Command("git", "-C", dir, "rev-parse", "--verify", "-q", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return "none"
	}
	return strings.TrimSpace(string(out))
}

func state(t *testing.T, dir string) string {
	t.Helper()
	return strings.Join([]string{
		headOrNone(t, dir),
		git(t, dir, "symbolic-ref", "HEAD"),
		git(t, dir, "status", "--porcelain=v1", "--untracked-files=all"),
		git(t, dir, "diff", "--cached", "--name-status"),
		git(t, dir, "for-each-ref", "refs/herrscher"),
	}, "\n")
}

func capture(t *testing.T, dir string) (Manifest, []byte) {
	t.Helper()
	var buf bytes.Buffer
	m, err := Capture(context.Background(), dir, &buf)
	if err != nil {
		t.Fatalf("Capture: %v", err)
	}
	return m, buf.Bytes()
}

func TestRoundTripRestoresTheWorkIdentically(t *testing.T) {
	src := fixtureRepo(t)
	before := state(t, src)
	m, bundle := capture(t, src)
	if after := state(t, src); after != before {
		t.Fatalf("capture changed the source worktree:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	dst := emptyTarget(t)
	if err := Restore(context.Background(), dst, bytes.NewReader(bundle), m); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if got, want := state(t, dst), before; got != want {
		t.Fatalf("restored state differs:\nwant:\n%s\ngot:\n%s", want, got)
	}
	if _, err := os.Stat(filepath.Join(dst, "ignored.log")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ignored file travelled: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "nested", "deep.txt")); err != nil {
		t.Fatalf("untracked nested file lost: %v", err)
	}
	if got := git(t, dst, "log", "--format=%s", "-n", "1"); got != "unpushed" {
		t.Fatalf("unpushed commit not restored, head is %q", got)
	}
}

func TestCaptureLeavesNoSnapshotRef(t *testing.T) {
	src := fixtureRepo(t)
	capture(t, src)
	if refs := git(t, src, "for-each-ref", "refs/herrscher"); refs != "" {
		t.Fatalf("snapshot ref left behind: %s", refs)
	}
}

func TestRestoreRefusesTamperedBundle(t *testing.T) {
	src := fixtureRepo(t)
	m, bundle := capture(t, src)
	bundle[len(bundle)/2] ^= 0xff
	dst := emptyTarget(t)
	before := state(t, dst)
	err := Restore(context.Background(), dst, bytes.NewReader(bundle), m)
	if !errors.Is(err, ErrDigestMismatch) {
		t.Fatalf("want ErrDigestMismatch, got %v", err)
	}
	if after := state(t, dst); after != before {
		t.Fatal("refused restore still changed the target")
	}
}

func TestRestoreRefusesBundleWithDigestMatchingButNotBundle(t *testing.T) {
	src := fixtureRepo(t)
	m, _ := capture(t, src)
	junk := []byte("not a bundle")
	m.Digest = sha256Hex(junk)
	err := Restore(context.Background(), emptyTarget(t), bytes.NewReader(junk), m)
	if !errors.Is(err, ErrBundleInvalid) {
		t.Fatalf("want ErrBundleInvalid, got %v", err)
	}
}

func TestRestoreRefusesBundleMissingItsPrerequisites(t *testing.T) {
	src := fixtureRepo(t)
	m, _ := capture(t, src)
	git(t, src, "update-ref", snapshotRefPrefix+m.Snapshot, m.Snapshot)
	git(t, src, "update-ref", snapshotRefPrefix+m.Index, m.Index)
	bundle, err := exec.Command("git", "-C", src, "bundle", "create", "-",
		snapshotRefPrefix+m.Snapshot, snapshotRefPrefix+m.Index, "^"+m.Head+"~1").Output()
	if err != nil {
		t.Fatalf("craft incomplete bundle: %v", err)
	}
	m.Digest = sha256Hex(bundle)
	err = Restore(context.Background(), emptyTarget(t), bytes.NewReader(bundle), m)
	if !errors.Is(err, ErrBundleInvalid) {
		t.Fatalf("want ErrBundleInvalid, got %v", err)
	}
}

func TestRestoreRefusesManifestOfAnotherHead(t *testing.T) {
	src := fixtureRepo(t)
	m, bundle := capture(t, src)
	m.Head = git(t, src, "rev-parse", "HEAD~1")
	err := Restore(context.Background(), emptyTarget(t), bytes.NewReader(bundle), m)
	if !errors.Is(err, ErrHeadMismatch) {
		t.Fatalf("want ErrHeadMismatch, got %v", err)
	}
}

func TestCaptureRefusesWhenNotAWorktree(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	_, err := Capture(context.Background(), dir, &bytes.Buffer{})
	if !errors.Is(err, ErrNotWorktree) {
		t.Fatalf("want ErrNotWorktree, got %v", err)
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
