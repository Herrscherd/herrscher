// Package sessionmove carries the work a worktree holds but has not published (its unpushed commits, its tracked
// changes, its staged state and its untracked files) into a git bundle, and restores that work on another checkout.
package sessionmove

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	snapshotRefPrefix = "refs/herrscher/move/"
	incomingRefPrefix = "refs/herrscher/incoming/"
	snapshotMessage   = "herrscher session move snapshot"
	indexMessage      = "herrscher session move index"
	identityName      = "herrscher"
	identityMail      = "herrscher@localhost"
	bundleFileName    = "move.bundle"
	refHeadsPrefix    = "refs/heads/"
)

var (
	// ErrNotWorktree reports a directory that is not a git worktree with at least one commit.
	ErrNotWorktree = errors.New("the directory is not a git worktree with a commit")
	// ErrDigestMismatch reports a bundle whose bytes differ from the digest recorded at capture.
	ErrDigestMismatch = errors.New("the bundle digest differs from the one recorded at capture")
	// ErrBundleInvalid reports a bundle that git refuses to verify or to fetch from.
	ErrBundleInvalid = errors.New("the bundle does not verify")
	// ErrHeadMismatch reports a bundle that does not hold the commits its manifest names.
	ErrHeadMismatch = errors.New("the bundle does not hold the commits the move recorded")
)

// Manifest is what capture records beside the bundle and what restore checks the bundle against. Snapshot holds
// the working tree, Index the staged state, both as commits on top of Head.
type Manifest struct {
	Branch   string
	Head     string
	Snapshot string
	Index    string
	Digest   string
}

// Capture writes the work of the worktree at dir into a bundle streamed to out and returns the manifest that
// describes it. The worktree, its index and its refs are left as they were: the snapshot is built on a temporary
// index and its refs are removed once the bundle is written.
func Capture(ctx context.Context, dir string, out io.Writer) (Manifest, error) {
	head, err := gitText(ctx, dir, nil, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return Manifest{}, fmt.Errorf("%w: %w", ErrNotWorktree, err)
	}
	branch, err := gitText(ctx, dir, nil, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		branch = ""
	}
	indexTree, err := gitText(ctx, dir, nil, "write-tree")
	if err != nil {
		return Manifest{}, fmt.Errorf("write the index tree of %s: %w", dir, err)
	}
	indexCommit, err := commitTree(ctx, dir, indexTree, head, indexMessage)
	if err != nil {
		return Manifest{}, err
	}
	snapshotTree, err := snapshotTree(ctx, dir, head)
	if err != nil {
		return Manifest{}, err
	}
	snapshot, err := commitTree(ctx, dir, snapshotTree, head, snapshotMessage)
	if err != nil {
		return Manifest{}, err
	}
	refs := []string{snapshotRefPrefix + snapshot, snapshotRefPrefix + indexCommit}
	for i, ref := range refs {
		target := []string{snapshot, indexCommit}[i]
		if _, err := gitText(ctx, dir, nil, "update-ref", ref, target); err != nil {
			return Manifest{}, fmt.Errorf("record the snapshot of %s: %w", dir, err)
		}
	}
	defer func() {
		for _, ref := range refs {
			_, _ = gitText(context.WithoutCancel(ctx), dir, nil, "update-ref", "-d", ref)
		}
	}()
	digest := sha256.New()
	if err := writeBundle(ctx, dir, io.MultiWriter(out, digest), refs); err != nil {
		return Manifest{}, err
	}
	return Manifest{
		Branch:   branch,
		Head:     head,
		Snapshot: snapshot,
		Index:    indexCommit,
		Digest:   hex.EncodeToString(digest.Sum(nil)),
	}, nil
}

func snapshotTree(ctx context.Context, dir, head string) (string, error) {
	scratch, err := os.MkdirTemp("", "herrscher-move-")
	if err != nil {
		return "", fmt.Errorf("make the scratch index of %s: %w", dir, err)
	}
	defer func() { _ = os.RemoveAll(scratch) }()
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(scratch, "index")}
	if _, err := gitText(ctx, dir, env, "read-tree", head); err != nil {
		return "", fmt.Errorf("read the head into the scratch index of %s: %w", dir, err)
	}
	if _, err := gitText(ctx, dir, env, "add", "--all", "--", "."); err != nil {
		return "", fmt.Errorf("stage the working tree of %s: %w", dir, err)
	}
	tree, err := gitText(ctx, dir, env, "write-tree")
	if err != nil {
		return "", fmt.Errorf("write the working tree of %s: %w", dir, err)
	}
	return tree, nil
}

func commitTree(ctx context.Context, dir, tree, head, message string) (string, error) {
	env := []string{
		"GIT_AUTHOR_NAME=" + identityName, "GIT_AUTHOR_EMAIL=" + identityMail,
		"GIT_COMMITTER_NAME=" + identityName, "GIT_COMMITTER_EMAIL=" + identityMail,
	}
	commit, err := gitText(ctx, dir, env, "commit-tree", tree, "-p", head, "-m", message)
	if err != nil {
		return "", fmt.Errorf("commit %s of %s: %w", message, dir, err)
	}
	return commit, nil
}

func writeBundle(ctx context.Context, dir string, out io.Writer, refs []string) error {
	cmd := gitCommand(ctx, dir, nil, append(append([]string{"bundle", "create", "-"}, refs...), "HEAD")...)
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = out, &stderr
	if err := cmd.Run(); err != nil {
		return gitError([]string{"bundle", "create"}, &stderr, err)
	}
	return nil
}

// Restore reads the bundle from in, checks it against the manifest, and rebuilds the captured work in dir, a
// worktree that must hold no file the move would overwrite. Nothing in dir is removed on failure: the caller
// decides what a half-restored worktree is, since only the caller knows whether the source still holds the work.
func Restore(ctx context.Context, dir string, in io.Reader, want Manifest) error {
	scratch, err := os.MkdirTemp("", "herrscher-move-")
	if err != nil {
		return fmt.Errorf("make the scratch directory of %s: %w", dir, err)
	}
	defer func() { _ = os.RemoveAll(scratch) }()
	bundle := filepath.Join(scratch, bundleFileName)
	if err := spool(in, bundle, want.Digest); err != nil {
		return err
	}
	if _, err := gitText(ctx, dir, nil, "bundle", "verify", bundle); err != nil {
		return fmt.Errorf("%w: %w", ErrBundleInvalid, err)
	}
	if err := requireRefs(ctx, dir, bundle, want.Snapshot, want.Index); err != nil {
		return err
	}
	incoming := []string{incomingRefPrefix + want.Snapshot, incomingRefPrefix + want.Index}
	for i, sha := range []string{want.Snapshot, want.Index} {
		if _, err := gitText(ctx, dir, nil, "fetch", "--no-write-fetch-head", bundle, snapshotRefPrefix+sha+":"+incoming[i]); err != nil {
			return fmt.Errorf("%w: %w", ErrBundleInvalid, err)
		}
	}
	defer func() {
		for _, ref := range incoming {
			_, _ = gitText(context.WithoutCancel(ctx), dir, nil, "update-ref", "-d", ref)
		}
	}()
	return apply(ctx, dir, incoming, want)
}

func spool(in io.Reader, path, wantDigest string) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create the bundle file: %w", err)
	}
	digest := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(file, digest), in)
	closeErr := file.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return fmt.Errorf("%w: %w", ErrBundleInvalid, err)
	}
	if hex.EncodeToString(digest.Sum(nil)) != wantDigest {
		return ErrDigestMismatch
	}
	return nil
}

func requireRefs(ctx context.Context, dir, bundle string, shas ...string) error {
	heads, err := gitText(ctx, dir, nil, "bundle", "list-heads", bundle)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBundleInvalid, err)
	}
	listed := make(map[string]bool)
	for _, line := range strings.Split(heads, "\n") {
		listed[line] = true
	}
	for _, sha := range shas {
		if !listed[sha+" "+snapshotRefPrefix+sha] {
			return ErrHeadMismatch
		}
	}
	return nil
}

func apply(ctx context.Context, dir string, incoming []string, want Manifest) error {
	snapshot, index := incoming[0], incoming[1]
	for _, ref := range []string{snapshot, index} {
		parent, err := gitText(ctx, dir, nil, "rev-parse", "--verify", ref+"^")
		if err != nil || parent != want.Head {
			return ErrHeadMismatch
		}
	}
	snapshotTree, err := gitText(ctx, dir, nil, "rev-parse", "--verify", snapshot+"^{tree}")
	if err != nil {
		return fmt.Errorf("read the snapshot tree: %w", err)
	}
	indexTree, err := gitText(ctx, dir, nil, "rev-parse", "--verify", index+"^{tree}")
	if err != nil {
		return fmt.Errorf("read the index tree: %w", err)
	}
	if _, err := gitText(ctx, dir, nil, "checkout", "--force", "--detach", want.Head); err != nil {
		return fmt.Errorf("check out %s: %w", want.Head, err)
	}
	if want.Branch != "" {
		if _, err := gitText(ctx, dir, nil, "update-ref", refHeadsPrefix+want.Branch, want.Head); err != nil {
			return fmt.Errorf("restore branch %s: %w", want.Branch, err)
		}
		if _, err := gitText(ctx, dir, nil, "symbolic-ref", "HEAD", refHeadsPrefix+want.Branch); err != nil {
			return fmt.Errorf("point HEAD at %s: %w", want.Branch, err)
		}
	}
	if _, err := gitText(ctx, dir, nil, "read-tree", "--reset", "-u", snapshotTree); err != nil {
		return fmt.Errorf("restore the working tree: %w", err)
	}
	if _, err := gitText(ctx, dir, nil, "read-tree", indexTree); err != nil {
		return fmt.Errorf("restore the index: %w", err)
	}
	return nil
}

func gitCommand(ctx context.Context, dir string, env []string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), env...)
	return cmd
}

func gitText(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	cmd := gitCommand(ctx, dir, env, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", gitError(args, &stderr, err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func gitError(args []string, stderr *bytes.Buffer, err error) error {
	if msg := strings.TrimSpace(stderr.String()); msg != "" {
		return fmt.Errorf("git %s: %s: %w", args[0], msg, err)
	}
	return fmt.Errorf("git %s: %w", args[0], err)
}
