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

// InventorySub is the verb a host answers with the worktrees of the repositories it is given.
const InventorySub = "inventory"

// DiscardSub is the verb a host answers by removing one of its worktrees.
const DiscardSub = "discard"

// InventoryRequest is what a host reads its worktrees with: the repositories of its projects and the sessions placed on it.
type InventoryRequest struct {
	Repos     []string          `json:"repos"`
	Occupants []OccupantRequest `json:"occupants"`
}

// OccupantRequest is a session of this machine placed on a host.
type OccupantRequest struct {
	Session  string `json:"session"`
	Path     string `json:"path"`
	Archived bool   `json:"archived"`
}

// DiscardRequest is what a host removes a worktree with.
type DiscardRequest struct {
	InventoryRequest
	Path  string `json:"path"`
	Force bool   `json:"force"`
}

// DiscardReply is the answer of a host to a removal: removed, or the refusal and what it is about.
type DiscardReply struct {
	Removed bool   `json:"removed,omitempty"`
	Refused string `json:"refused,omitempty"`
	About   string `json:"about,omitempty"`
}

func wireOccupants(occupants []Occupant) []OccupantRequest {
	wire := make([]OccupantRequest, 0, len(occupants))
	for _, occupant := range occupants {
		wire = append(wire, OccupantRequest{Session: occupant.Session, Path: occupant.Path, Archived: occupant.Archived})
	}
	return wire
}

const (
	flagInstance = "--instance"
	flagName     = "--name"
	flagRepo     = "--repo"
	flagBranch   = "--branch"
	flagStart    = "--start"
)

// BranchExistsRefusal is the refused value a host answers when the branch it was asked to create already exists.
const BranchExistsRefusal = "branch_exists"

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
	return r.create(ctx, repo, name, "", base)
}

// CheckoutBranch creates the worktree of repo on the remote host on a new branch named branch.
func (r *Remote) CheckoutBranch(ctx context.Context, repo, name, branch, base string) (Checkout, error) {
	return r.create(ctx, repo, name, branch, base)
}

func (r *Remote) create(ctx context.Context, repo, name, branch, base string) (Checkout, error) {
	argv := []string{subWorktree, "create", flagRepo, repo, flagName, name, flagInstance, r.instanceID}
	if branch != "" {
		argv = append(argv, flagBranch+"="+branch)
	}
	if base != "" {
		argv = append(argv, "--base", base)
	}
	var out struct {
		Path    string `json:"path"`
		Base    string `json:"base"`
		Refused string `json:"refused"`
		Created *struct {
			Branch string `json:"branch"`
			Start  string `json:"start"`
		} `json:"created"`
	}
	if err := r.call(ctx, argv, &out); err != nil {
		return Checkout{}, err
	}
	if out.Refused == BranchExistsRefusal {
		return Checkout{}, refuse(RefusedBranchExists, branch)
	}
	checkout := Checkout{Path: out.Path, Base: out.Base}
	if out.Created != nil {
		checkout.Created = BranchCreation{Branch: out.Created.Branch, Start: out.Created.Start}
	}
	return checkout, nil
}

// DropBranch deletes, on the remote host, the branch of created when it still points at its starting commit.
func (r *Remote) DropBranch(ctx context.Context, repo string, created BranchCreation) (bool, error) {
	argv := []string{subWorktree, "drop-branch", flagRepo, repo, flagBranch, created.Branch, flagStart, created.Start}
	var out struct {
		Dropped bool `json:"dropped"`
	}
	err := r.call(ctx, argv, &out)
	return out.Dropped, err
}

// Path returns the worktree directory Create makes for name inside repo on the
// remote host.
func (r *Remote) Path(repo, name string) string {
	return sessionPathIn(repo, r.instanceID, name)
}

// Claim reserves nothing: worktree delete only removes folders of this machine, so a remote host's worktree has nothing to reserve here.
func (r *Remote) Claim(string) (Claim, error) { return Claim{}, nil }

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
		return "", NewFailure(r.messages, clitext.WorktreeBranchUnreadable, clitext.Params{clitext.ParamPath: strconv.Quote(path)}, cause)
	}
	return strings.TrimSpace(stdout.String()), nil
}

const worktreeFlag = "--worktree"

// Materialize ships an agent's provisioning files into a remote worktree. The
// payload is a tar stream, which the verb on the far side extracts before
// adding the git excludes that materialization owns.
func (r *Remote) Materialize(ctx context.Context, worktreePath string, payload io.Reader) error {
	return r.materialize(ctx, []string{worktreeFlag, worktreePath}, payload)
}

// ProvisionMCP regenerates the provider files of a backend kind for the MCP servers a remote worktree has, from the JSON payload that names the kind and carries the servers.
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
		return NewFailure(r.messages, clitext.WorktreeRemoteMaterialize, clitext.Params{clitext.ParamWhere: r.run.Describe()}, cause)
	}
	return nil
}

// ListWorktrees returns the JSON the host answers for the worktrees of this instance in repos, sent on standard input.
func (r *Remote) ListWorktrees(ctx context.Context, repos []string, occupants []Occupant) ([]byte, error) {
	payload, err := json.Marshal(InventoryRequest{Repos: repos, Occupants: wireOccupants(occupants)})
	if err != nil {
		return nil, err
	}
	var out json.RawMessage
	if err := r.exchange(ctx, []string{subWorktree, InventorySub, flagInstance, r.instanceID}, bytes.NewReader(payload), &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Discard removes the worktree at path on the remote host with the facts of this machine about it. The host refuses what
// a local removal refuses, and the refusal comes back as the same [RefusedError].
func (r *Remote) Discard(ctx context.Context, repos []string, occupants []Occupant, path string, force bool) error {
	payload, err := json.Marshal(DiscardRequest{
		InventoryRequest: InventoryRequest{Repos: repos, Occupants: wireOccupants(occupants)},
		Path:             path,
		Force:            force,
	})
	if err != nil {
		return err
	}
	var out DiscardReply
	if err := r.exchange(ctx, []string{subWorktree, DiscardSub, flagInstance, r.instanceID}, bytes.NewReader(payload), &out); err != nil {
		return err
	}
	if out.Refused != "" {
		refusal, known := refusalNamed(out.Refused)
		if !known {
			return r.discardUnreadable(out.Refused)
		}
		return refuse(refusal, out.About)
	}
	if !out.Removed {
		return r.discardUnreadable("")
	}
	return nil
}

func (r *Remote) discardUnreadable(value string) error {
	return NewFailure(r.messages, clitext.WorktreeRemoteUnreadable, clitext.Params{clitext.ParamCommand: subWorktree + " " + DiscardSub, clitext.ParamWhere: r.run.Describe(), clitext.ParamOutput: strconv.Quote(value)}, nil)
}

// InventorySub is the verb a host answers with the worktrees of the repositories it is given.

func (r *Remote) call(ctx context.Context, argv []string, into any) error {
	return r.exchange(ctx, argv, nil, into)
}

func (r *Remote) exchange(ctx context.Context, argv []string, stdin io.Reader, into any) error {
	cmd := r.run.Command(ctx, "", append([]string{r.bin}, argv...)...)
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	what := strings.Join(argv[:2], " ")
	if err := cmd.Run(); err != nil {
		cause := reason(stderr.String(), err)
		return NewFailure(r.messages, clitext.WorktreeRemoteCall, clitext.Params{clitext.ParamCommand: what, clitext.ParamWhere: r.run.Describe()}, cause)
	}
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), into); err != nil {
		return NewFailure(r.messages, clitext.WorktreeRemoteUnreadable, clitext.Params{clitext.ParamCommand: what, clitext.ParamWhere: r.run.Describe(), clitext.ParamOutput: strconv.Quote(stdout.String())}, err)
	}
	return nil
}

func reason(stderr string, err error) error {
	if msg := strings.TrimSpace(stderr); msg != "" {
		return fmt.Errorf("%s: %w", msg, err)
	}
	return err
}
