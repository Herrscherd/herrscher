package sessionmove

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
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
	cmd := gitenv.Command(t.Context(), append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func entriesIn(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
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
	cmd := gitenv.Command(t.Context(), "-C", dir, "rev-parse", "--verify", "-q", "HEAD")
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

func receiveAndApply(t *testing.T, dst string, bundle []byte, m Manifest) error {
	t.Helper()
	digest, err := Receive(context.Background(), dst, bytes.NewReader(bundle))
	if err != nil {
		return err
	}
	if digest != m.Digest {
		return ErrDigestMismatch
	}
	return Apply(context.Background(), dst, m)
}

func isolateTempDir(t *testing.T) string {
	t.Helper()
	scratch := t.TempDir()
	t.Setenv("TMPDIR", scratch)
	return scratch
}

func TestRoundTripRestoresTheWorkIdentically(t *testing.T) {
	src := fixtureRepo(t)
	before := state(t, src)
	m, bundle := capture(t, src)
	if after := state(t, src); after != before {
		t.Fatalf("capture changed the source worktree:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	dst := emptyTarget(t)
	if err := receiveAndApply(t, dst, bundle, m); err != nil {
		t.Fatalf("receive and apply: %v", err)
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

func TestCaptureAndReceiveLeaveNoScratchBehind(t *testing.T) {
	src := fixtureRepo(t)
	dst := emptyTarget(t)
	scratch := isolateTempDir(t)
	_, bundle := capture(t, src)
	if n := entriesIn(t, scratch); n != 0 {
		t.Fatalf("capture left %d scratch entries", n)
	}
	if _, err := Receive(context.Background(), dst, bytes.NewReader(bundle)); err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if n := entriesIn(t, scratch); n != 0 {
		t.Fatalf("receive left %d scratch entries", n)
	}
}

func TestReceiveDigestIsTheDigestOfTheBytesRead(t *testing.T) {
	src := fixtureRepo(t)
	m, bundle := capture(t, src)
	digest, err := Receive(context.Background(), emptyTarget(t), bytes.NewReader(bundle))
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if digest != m.Digest || digest != sha256Hex(bundle) {
		t.Fatalf("digest = %s, want %s", digest, m.Digest)
	}
}

func TestReceiveRefusesTamperedBundle(t *testing.T) {
	src := fixtureRepo(t)
	m, bundle := capture(t, src)
	bundle[len(bundle)/2] ^= 0xff
	digest, err := Receive(context.Background(), emptyTarget(t), bytes.NewReader(bundle))
	if err == nil && digest == m.Digest {
		t.Fatal("a tampered bundle was received under the digest recorded at capture")
	}
	if err != nil && !errors.Is(err, ErrBundleInvalid) {
		t.Fatalf("want ErrBundleInvalid or another digest, got %v", err)
	}
}

func TestReceiveRefusesBundleThatIsNotOne(t *testing.T) {
	_, err := Receive(context.Background(), emptyTarget(t), bytes.NewReader([]byte("not a bundle")))
	if !errors.Is(err, ErrBundleInvalid) {
		t.Fatalf("want ErrBundleInvalid, got %v", err)
	}
}

func TestReceiveRefusesBundleMissingItsPrerequisites(t *testing.T) {
	src := fixtureRepo(t)
	m, _ := capture(t, src)
	git(t, src, "update-ref", snapshotRefPrefix+m.Snapshot, m.Snapshot)
	git(t, src, "update-ref", snapshotRefPrefix+m.Index, m.Index)
	bundle, err := gitenv.Command(t.Context(), "-C", src, "bundle", "create", "-",
		snapshotRefPrefix+m.Snapshot, snapshotRefPrefix+m.Index, "^"+m.Head+"~1").Output()
	if err != nil {
		t.Fatalf("craft incomplete bundle: %v", err)
	}
	_, err = Receive(context.Background(), emptyTarget(t), bytes.NewReader(bundle))
	if !errors.Is(err, ErrBundleInvalid) {
		t.Fatalf("want ErrBundleInvalid, got %v", err)
	}
}

func TestApplyRefusesManifestOfAnotherHead(t *testing.T) {
	src := fixtureRepo(t)
	m, bundle := capture(t, src)
	dst := emptyTarget(t)
	if _, err := Receive(context.Background(), dst, bytes.NewReader(bundle)); err != nil {
		t.Fatalf("Receive: %v", err)
	}
	m.Head = git(t, src, "rev-parse", "HEAD~1")
	if err := Apply(context.Background(), dst, m); !errors.Is(err, ErrHeadMismatch) {
		t.Fatalf("want ErrHeadMismatch, got %v", err)
	}
}

func TestApplyRefusesWhenNothingWasReceived(t *testing.T) {
	src := fixtureRepo(t)
	m, _ := capture(t, src)
	if err := Apply(context.Background(), emptyTarget(t), m); !errors.Is(err, ErrHeadMismatch) {
		t.Fatalf("want ErrHeadMismatch, got %v", err)
	}
}

func TestDiscardRemovesStagedRefsWithoutTouchingTheWorktree(t *testing.T) {
	src := fixtureRepo(t)
	_, bundle := capture(t, src)
	dst := emptyTarget(t)
	before := state(t, dst)
	if _, err := Receive(context.Background(), dst, bytes.NewReader(bundle)); err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if refs := git(t, dst, "for-each-ref", incomingRefPrefix); refs == "" {
		t.Fatal("receive staged no ref")
	}
	if err := Discard(context.Background(), dst); err != nil {
		t.Fatalf("Discard: %v", err)
	}
	if after := state(t, dst); after != before {
		t.Fatalf("discard changed the target:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestDiscardIsSafeWhenNothingWasStaged(t *testing.T) {
	if err := Discard(context.Background(), emptyTarget(t)); err != nil {
		t.Fatalf("Discard on a clean target: %v", err)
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
