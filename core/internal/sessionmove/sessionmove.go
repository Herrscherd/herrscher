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

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	snapshotRefPrefix  = "refs/herrscher/move/"
	incomingRefPrefix  = "refs/herrscher/incoming/"
	snapshotMessage    = "herrscher session move snapshot"
	indexMessage       = "herrscher session move index"
	identityName       = "herrscher"
	identityMail       = "herrscher@localhost"
	bundleFileName     = "move.bundle"
	refHeadsPrefix     = "refs/heads/"
	maxBundleBytes     = 1 << 30
	maxTranscriptBytes = 256 << 20
	bundleFileMode     = 0o600
)

var (
	// ErrNotWorktree reports a directory that is not a git worktree with at least one commit.
	ErrNotWorktree = localized.NewSentinel(clitext.HostFaultMoveNotWorktree, "the directory is not a git worktree with a commit")
	// ErrDigestMismatch reports a bundle whose bytes differ from the digest recorded at capture.
	ErrDigestMismatch = localized.NewSentinel(clitext.HostFaultMoveDigestMismatch, "the bundle digest differs from the one recorded at capture")
	// ErrBundleInvalid reports a bundle that git refuses to verify or to fetch from.
	ErrBundleInvalid = localized.NewSentinel(clitext.HostFaultMoveBundleInvalid, "the bundle does not verify")
	// ErrHeadMismatch reports a bundle that does not hold the commits its manifest names.
	ErrHeadMismatch = localized.NewSentinel(clitext.HostFaultMoveHeadMismatch, "the bundle does not hold the commits the move recorded")
	// ErrBundleTooLarge reports a bundle longer than the limit a move accepts.
	ErrBundleTooLarge = localized.NewSentinel(clitext.HostFaultMoveBundleTooLarge, "the bundle is larger than a session move accepts")
	// ErrTranscriptUnreadable reports a conversation transcript the origin cannot open.
	ErrTranscriptUnreadable = localized.NewSentinel(clitext.HostFaultMoveTranscriptUnreadable, "the conversation transcript of the session cannot be read on its origin")
	// ErrProfileUnavailable reports an account profile the machine does not have set up and connected under the backend.
	ErrProfileUnavailable = localized.NewSentinel(clitext.HostFaultMoveProfileUnavailable, "the account profile is not set up on this machine: create it there and sign in, then retry")
	// ErrBadValue reports a value of a move step that would not travel as one plain argument.
	ErrBadValue = localized.NewSentinel(clitext.HostFaultMoveBadValue, "a value of the session move is not a plain name or token")
	// ErrTranscriptTooLarge reports a conversation transcript longer than the limit a move carries.
	ErrTranscriptTooLarge = localized.NewSentinel(clitext.HostFaultMoveTranscriptTooLarge, "the conversation transcript of the session is larger than a session move carries")
)

// Manifest is what capture records beside the bundle and what restore checks the bundle against. Snapshot holds
// the working tree, Index the staged state, both as commits on top of Head.
type Manifest struct {
	Branch   string `json:"branch"`
	Head     string `json:"head"`
	Snapshot string `json:"snapshot"`
	Index    string `json:"index"`
	Digest   string `json:"digest"`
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
	tree, err := snapshotTree(ctx, dir, head)
	if err != nil {
		return Manifest{}, err
	}
	snapshot, err := commitTree(ctx, dir, tree, head, snapshotMessage)
	if err != nil {
		return Manifest{}, err
	}
	refs := []string{snapshotRefPrefix + snapshot, snapshotRefPrefix + indexCommit}
	if err := recordRefs(ctx, dir, refs, []string{snapshot, indexCommit}); err != nil {
		return Manifest{}, errors.Join(err, removeRefs(context.WithoutCancel(ctx), dir, refs))
	}
	digest := sha256.New()
	writeErr := writeBundle(ctx, dir, io.MultiWriter(out, digest), refs)
	if err := errors.Join(writeErr, removeRefs(context.WithoutCancel(ctx), dir, refs)); err != nil {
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

func recordRefs(ctx context.Context, dir string, refs, targets []string) error {
	for i, ref := range refs {
		if _, err := gitText(ctx, dir, nil, "update-ref", ref, targets[i]); err != nil {
			return fmt.Errorf("record the snapshot of %s: %w", dir, err)
		}
	}
	return nil
}

func removeRefs(ctx context.Context, dir string, refs []string) error {
	var errs []error
	for _, ref := range refs {
		if _, err := gitText(ctx, dir, nil, "update-ref", "-d", ref); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func snapshotTree(ctx context.Context, dir, head string) (string, error) {
	return withScratch(dir, func(scratch string) (string, error) {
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
	})
}

func withScratch[T any](dir string, use func(scratch string) (T, error)) (T, error) {
	var zero T
	scratch, err := os.MkdirTemp("", "herrscher-move-")
	if err != nil {
		return zero, fmt.Errorf("make the scratch directory of %s: %w", dir, err)
	}
	value, useErr := use(scratch)
	return value, errors.Join(useErr, os.RemoveAll(scratch))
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

// Receive reads a bundle from stream, verifies that git can read it, and stages every snapshot it holds under the
// incoming refs of dir, without touching the worktree. It returns the digest of the bytes read, which the caller
// compares with the one the origin recorded. Staged refs are removed by [Apply] or [Discard].
func Receive(ctx context.Context, dir string, stream io.Reader) (string, error) {
	return withScratch(dir, func(scratch string) (string, error) {
		bundle := filepath.Join(scratch, bundleFileName)
		digest, err := spool(stream, bundle, maxBundleBytes)
		if err != nil {
			return "", err
		}
		if err := stageSnapshots(ctx, dir, bundle); err != nil {
			return "", err
		}
		return digest, nil
	})
}

func stageSnapshots(ctx context.Context, dir, bundle string) error {
	heads, err := gitText(ctx, dir, nil, "bundle", "list-heads", gitenv.EndOfOptions, bundle)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBundleInvalid, err)
	}
	for _, line := range strings.Split(heads, "\n") {
		_, ref, found := strings.Cut(line, " ")
		if !found || !strings.HasPrefix(ref, snapshotRefPrefix) {
			continue
		}
		staged := incomingRefPrefix + strings.TrimPrefix(ref, snapshotRefPrefix)
		if _, err := gitText(ctx, dir, nil, "fetch", "--no-write-fetch-head", gitenv.EndOfOptions, bundle, ref+":"+staged); err != nil {
			return fmt.Errorf("%w: %w", ErrBundleInvalid, err)
		}
	}
	return nil
}

func spool(stream io.Reader, path string, limit int64) (string, error) {
	file, err := openConfined(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, bundleFileMode)
	if err != nil {
		return "", fmt.Errorf("create the bundle file: %w", err)
	}
	digest := sha256.New()
	limited := &io.LimitedReader{R: stream, N: limit + 1}
	_, copyErr := io.Copy(io.MultiWriter(file, digest), limited)
	closeErr := file.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return "", fmt.Errorf("%w: %w", ErrBundleInvalid, err)
	}
	if limited.N <= 0 {
		return "", ErrBundleTooLarge
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func openConfined(path string, flag int, perm os.FileMode) (*os.File, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("open the directory of %s: %w", path, err)
	}
	file, openErr := root.OpenFile(filepath.Base(path), flag, perm)
	if joined := errors.Join(openErr, root.Close()); joined != nil {
		if file != nil {
			return nil, errors.Join(joined, file.Close())
		}
		return nil, joined
	}
	return file, nil
}

// Apply rebuilds the work described by want in dir from the refs [Receive] staged, and removes those refs. The
// worktree must be the one the move created for the session: its files and its branch are replaced.
func Apply(ctx context.Context, dir string, want Manifest) error {
	snapshot := incomingRefPrefix + want.Snapshot
	index := incomingRefPrefix + want.Index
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
	return Discard(ctx, dir)
}

// Discard removes the refs [Receive] staged in dir. It is safe to call when nothing was staged.
func Discard(ctx context.Context, dir string) error {
	listed, err := gitText(ctx, dir, nil, "for-each-ref", "--format=%(refname)", incomingRefPrefix)
	if err != nil {
		return err
	}
	for _, ref := range strings.Split(listed, "\n") {
		if ref == "" {
			continue
		}
		if _, err := gitText(ctx, dir, nil, "update-ref", "-d", ref); err != nil {
			return err
		}
	}
	return nil
}

func gitCommand(ctx context.Context, dir string, env []string, args ...string) *exec.Cmd {
	cmd := gitenv.Command(ctx, append([]string{"-C", dir}, args...)...)
	gitenv.Extend(cmd, env)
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
