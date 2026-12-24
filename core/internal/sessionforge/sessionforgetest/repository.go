// Package sessionforgetest sets up what the tests of the work of the sessions at the forge share: a clone with a remote,
// the state that records it, a forge the host knows and a clock a test moves.
package sessionforgetest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
)

const (
	// Base is the branch the remote of a test clone starts from.
	Base = "master"
	// Branch is the branch a test clone works on.
	Branch = "feat"

	trackedFile = "frame.go"
	trackedMode = 0o600
)

// Clone returns a clone on Branch, one commit ahead of Base, both pushed to a remote that answers at the address of
// the fake forge.
func Clone(tb testing.TB) string {
	tb.Helper()
	dir := EmptyClone(tb)
	Commit(tb, dir, "v1\n")
	Git(tb, dir, "push", "-q", checkout.OriginRemote, Base)
	Git(tb, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+Base)
	Git(tb, dir, "checkout", "-q", "-b", Branch)
	Commit(tb, dir, "v2\n")
	Git(tb, dir, "push", "-q", checkout.OriginRemote, Branch)
	return dir
}

// EmptyClone returns a clone without a commit of an empty remote that answers at the address of the fake forge.
func EmptyClone(tb testing.TB) string {
	tb.Helper()
	root := tb.TempDir()
	bare := filepath.Join(root, "bare.git")
	dir := filepath.Join(root, "work")
	Git(tb, root, "init", "-q", "--bare", bare)
	Git(tb, root, "init", "-q", "-b", Base, dir)
	Git(tb, dir, "remote", "add", checkout.OriginRemote, forgefake.URL)
	RouteForge(tb, bare)
	return dir
}

// RouteForge makes git answer the address of the fake forge from target.
func RouteForge(tb testing.TB, target string) {
	tb.Helper()
	gitenvtest.IsolateGlobalConfig(tb, "[url \""+target+"\"]\n\tinsteadOf = "+forgefake.URL+"\n")
}

// Commit writes content to the tracked file of dir and commits it.
func Commit(tb testing.TB, dir, content string) {
	tb.Helper()
	Write(tb, dir, content)
	Git(tb, dir, "add", "-A")
	Git(tb, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "change")
}

// Write writes content to the tracked file of dir and leaves it uncommitted.
func Write(tb testing.TB, dir, content string) {
	tb.Helper()
	if err := os.WriteFile(filepath.Join(dir, trackedFile), []byte(content), trackedMode); err != nil {
		tb.Fatal(err)
	}
}

// Git runs git in dir and fails the test when git refuses.
func Git(tb testing.TB, dir string, args ...string) {
	tb.Helper()
	cmd := gitenv.Command(tb.Context(), args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		tb.Fatalf("git %v: %s: %v", args, out, err)
	}
}
