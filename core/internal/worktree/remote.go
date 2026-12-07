package worktree

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
)

const (
	flagInstance = "--instance"
	flagName     = "--name"
	flagRepo     = "--repo"
)

// Commander is the part of a runner this package needs: build the command that
// runs argv somewhere, and name that somewhere for an error message. Declared
// here, on the consumer side, so the worktree package depends on an idea rather
// than on the runner package.
type Commander interface {
	Command(ctx context.Context, dir string, argv ...string) *exec.Cmd
	Describe() string
}

// Remote is the worktree lifecycle on another machine. It implements the same
// port Worktreer does by calling `herrscher worktree` over there and reading its
// JSON: the filesystem work stays where the filesystem is, and one operation
// costs one round trip instead of ten.
type Remote struct {
	messages   *clitext.Messages
	run        Commander
	bin        string
	instanceID string
}

// NewRemote builds a Remote driving bin through run.
func NewRemote(messages *clitext.Messages, run Commander, bin, instanceID string) *Remote {
	return &Remote{messages: messages, run: run, bin: bin, instanceID: instanceID}
}

// Branch is pure string work, so it is answered here. Paying a round trip to be
// told a name this process can compute would be a round trip for nothing.
func (r *Remote) Branch(name string) string { return branchFor(r.instanceID, name) }

// Create creates a worktree for repo on the remote host and returns its path.
func (r *Remote) Create(ctx context.Context, repo, name, base string) (string, error) {
	checkout, err := r.Checkout(ctx, repo, name, base)
	return checkout.Path, err
}

// Checkout creates a worktree for repo on the remote host and reports the base its branch starts from.
func (r *Remote) Checkout(ctx context.Context, repo, name, base string) (Checkout, error) {
	argv := []string{subWorktree, "create", flagRepo, repo, flagName, name, flagInstance, r.instanceID}
	if base != "" {
		argv = append(argv, "--base", base)
	}
	var out struct {
		Path string `json:"path"`
		Base string `json:"base"`
	}
	if err := r.call(ctx, argv, &out); err != nil {
		return Checkout{}, err
	}
	return Checkout{Path: out.Path, Base: out.Base}, nil
}

// Path returns the worktree directory Create makes for name inside repo on the
// remote host.
func (r *Remote) Path(repo, name string) string {
	return sessionPathIn(repo, r.instanceID, name)
}

// PreExisting reports whether Create would reuse a worktree. It has no error
// return, so a host that cannot answer is reported as "yes, one is there": that
// is the direction where a failed rollback leaves a directory behind, rather
// than the one where it deletes work it never created.
func (r *Remote) PreExisting(ctx context.Context, repo, name string) bool {
	var out struct {
		PreExisting bool `json:"preExisting"`
	}
	if err := r.call(ctx, []string{subWorktree, "pre-existing", flagRepo, repo, flagName, name, flagInstance, r.instanceID}, &out); err != nil {
		return true
	}
	return out.PreExisting
}

// RemoveAt deletes the worktree of repo recorded at path on the remote host. The
// path must be a session directory of this instance, and its directory name is
// what travels, so a renamed session removes the worktree it was created with.
func (r *Remote) RemoveAt(ctx context.Context, repo, path string, force bool) error {
	root := filepath.Join(repo, sessionsDir, r.instanceID)
	dir, ok := recordedChild(root, path)
	if !ok {
		return outsideRoot(r.messages, path, root)
	}
	argv := []string{subWorktree, "remove", flagRepo, repo, flagName, dir, flagInstance, r.instanceID}
	if force {
		argv = append(argv, "--force")
	}
	var out struct {
		Removed bool `json:"removed"`
	}
	return r.call(ctx, argv, &out)
}

// Scratch creates the scratch directory for name under root on the remote host.
func (r *Remote) Scratch(_, _ string) (string, error) {
	return "", NewFailure(r.messages, clitext.WorktreeRemoteScratch, clitext.Params{clitext.ParamWhere: r.run.Describe()}, nil)
}

// ScratchPath returns the scratch directory path for name under root.
func (r *Remote) ScratchPath(root, name string) string {
	return scratchPathIn(root, r.instanceID, name)
}

// RemoveScratchAt has nothing to delete: a remote host never gets a scratch
// directory, since Scratch refuses to make one there.
func (r *Remote) RemoveScratchAt(_, _ string) error { return nil }

// BranchAt reads the branch checked out in the worktree at path on the remote
// host.
func (r *Remote) BranchAt(ctx context.Context, path string) (string, error) {
	cmd := r.run.Command(ctx, "", "git", "-C", path, "symbolic-ref", "--short", "HEAD")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		cause := reason(stderr.String(), err)
		return "", NewFailure(r.messages, clitext.WorktreeBranchUnreadable, clitext.Params{clitext.ParamPath: strconv.Quote(path), clitext.ParamErr: cause}, cause)
	}
	return strings.TrimSpace(stdout.String()), nil
}

const worktreeFlag = "--worktree"

// ApplyAgent merges the settings and provider file hashes of a staged agent into a remote worktree, refusing what a local materialization refuses, and it runs before Materialize.
func (r *Remote) ApplyAgent(ctx context.Context, worktreePath string, payload io.Reader) error {
	return r.materialize(ctx, []string{worktreeFlag, worktreePath, "--agent"}, payload)
}

// Materialize ships an agent's provisioning files into a remote worktree. The
// payload is a tar stream, which the verb on the far side extracts before
// adding the git excludes that materialization owns.
func (r *Remote) Materialize(ctx context.Context, worktreePath string, payload io.Reader) error {
	return r.materialize(ctx, []string{worktreeFlag, worktreePath}, payload)
}

// ProvisionMCP regenerates the provider files of the MCP servers a remote worktree has from the JSON list of servers its payload carries, and an empty list clears them.
func (r *Remote) ProvisionMCP(ctx context.Context, worktreePath string, payload io.Reader) error {
	return r.materialize(ctx, []string{worktreeFlag, worktreePath, "--mcp"}, payload)
}

func (r *Remote) materialize(ctx context.Context, flags []string, payload io.Reader) error {
	cmd := r.run.Command(ctx, "", append([]string{r.bin, "worktree", "materialize"}, flags...)...)
	cmd.Stdin = payload
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		cause := reason(stderr.String(), err)
		return NewFailure(r.messages, clitext.WorktreeRemoteMaterialize, clitext.Params{clitext.ParamWhere: r.run.Describe(), clitext.ParamErr: cause}, cause)
	}
	return nil
}

func (r *Remote) call(ctx context.Context, argv []string, into any) error {
	cmd := r.run.Command(ctx, "", append([]string{r.bin}, argv...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	what := strings.Join(argv[:2], " ")
	if err := cmd.Run(); err != nil {
		cause := reason(stderr.String(), err)
		return NewFailure(r.messages, clitext.WorktreeRemoteCall, clitext.Params{clitext.ParamCommand: what, clitext.ParamWhere: r.run.Describe(), clitext.ParamErr: cause}, cause)
	}
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), into); err != nil {
		return NewFailure(r.messages, clitext.WorktreeRemoteUnreadable, clitext.Params{clitext.ParamCommand: what, clitext.ParamWhere: r.run.Describe(), clitext.ParamOutput: strconv.Quote(stdout.String()), clitext.ParamErr: err}, err)
	}
	return nil
}

func reason(stderr string, err error) error {
	if msg := strings.TrimSpace(stderr); msg != "" {
		return fmt.Errorf("%s: %w", msg, err)
	}
	return err
}
