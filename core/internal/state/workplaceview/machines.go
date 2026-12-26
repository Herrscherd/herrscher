package workplaceview

import (
	"context"
	"errors"
	"os"

	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

// Worktrees makes and removes the folders of the sessions on one machine.
type Worktrees interface {
	worktree.BranchReader
	Checkout(ctx context.Context, repo, name, base string) (worktree.Checkout, error)
	CheckoutBranch(ctx context.Context, repo, name, branch, base string) (worktree.Checkout, error)
	DropBranch(ctx context.Context, repo string, created worktree.BranchCreation) (bool, error)
	PreExisting(ctx context.Context, repo, name string) bool
	Claim(path string) (worktree.Claim, error)
	Path(repo, name string) string
	RemoveAt(ctx context.Context, repo, path string, force bool) error
	Resume(ctx context.Context, repo, path string) (worktree.Checkout, error)
	Scratch(root, name string) (path string, err error)
	ScratchPath(root, name string) string
	RemoveScratchAt(root, path string) error
}

// Hosts gives the folders of the sessions of each host, by its name, empty for this machine. EnsureProject brings the repository of a project on the host when it is not there yet.
type Hosts interface {
	Worktrees(name string) (Worktrees, error)
	Workspace(name string) (string, error)
	EnsureProject(ctx context.Context, name, project, repo string) error
}

// Machines gives the machines of Hosts.
type Machines struct {
	Hosts Hosts
}

// On returns the machine named host, empty for this one.
func (m Machines) On(host string) (workplace.Machine, error) {
	worktrees, err := m.Hosts.Worktrees(host)
	if err != nil {
		return nil, err
	}
	root, err := m.Hosts.Workspace(host)
	if err != nil {
		return nil, err
	}
	return machine{host: host, root: root, hosts: m.Hosts, worktrees: worktrees}, nil
}

type machine struct {
	host      string
	root      string
	hosts     Hosts
	worktrees Worktrees
}

func (m machine) Root() string {
	return m.root
}

func (m machine) Directory(repository string) string {
	return projects.RepoDirectory(m.root, repository)
}

func (m machine) Ensure(ctx context.Context, project, directory string) error {
	return m.hosts.EnsureProject(ctx, m.host, project, directory)
}

func (m machine) CopyPath(directory, session string) string {
	return m.worktrees.Path(directory, session)
}

func (m machine) SessionBranch(session string) string {
	return m.worktrees.Branch(session)
}

func (m machine) BranchAt(ctx context.Context, path string) (string, error) {
	return worktree.SessionBranch(ctx, m.worktrees, path)
}

func (m machine) Exists(ctx context.Context, directory, session string) bool {
	return m.worktrees.PreExisting(ctx, directory, session)
}

func (m machine) Reserve(path string) (func(), error) {
	claim, err := m.worktrees.Claim(path)
	if err != nil {
		return nil, meaning(err, worktree.ErrClaimed, workplace.ErrReserved)
	}
	return claim.Release, nil
}

func (m machine) Checkout(ctx context.Context, asked workplace.Asked) (workplace.Checkout, error) {
	checkout, err := m.checkout(ctx, asked)
	if err != nil {
		return workplace.Checkout{}, branchMeaning(err)
	}
	created := workplace.Branch{Name: checkout.Created.Branch, Start: checkout.Created.Start}
	return workplace.Checkout{Path: checkout.Path, Base: checkout.Base, Created: created}, nil
}

func (m machine) checkout(ctx context.Context, asked workplace.Asked) (worktree.Checkout, error) {
	if asked.Branch == "" {
		return m.worktrees.Checkout(ctx, asked.Directory, asked.Session, asked.Base)
	}
	return m.worktrees.CheckoutBranch(ctx, asked.Directory, asked.Session, asked.Branch, asked.Base)
}

func (m machine) Remove(ctx context.Context, directory, path string, force bool) error {
	return meaning(m.worktrees.RemoveAt(ctx, directory, path, force), worktree.ErrOutsideRoot, workplace.ErrUnmanaged)
}

func (m machine) Resume(ctx context.Context, directory, path string) error {
	_, err := m.worktrees.Resume(ctx, directory, path)
	if _, refusal := errors.AsType[*worktree.RefusedError](err); refusal {
		return &meantError{cause: err, means: workplace.ErrNotResumable}
	}
	return err
}

func (m machine) DropBranch(ctx context.Context, directory string, created workplace.Branch) error {
	_, err := m.worktrees.DropBranch(ctx, directory, worktree.BranchCreation{Branch: created.Name, Start: created.Start})
	return err
}

func (m machine) ScratchPath(directory, session string) string {
	return m.worktrees.ScratchPath(directory, session)
}

func (m machine) Scratch(directory, session string) (string, bool, error) {
	_, absent := os.Stat(m.worktrees.ScratchPath(directory, session))
	path, err := m.worktrees.Scratch(directory, session)
	return path, absent == nil, err
}

func (m machine) RemoveScratch(directory, path string) error {
	return m.worktrees.RemoveScratchAt(directory, path)
}

type meantError struct {
	cause error
	means error
}

func (e *meantError) Error() string {
	return e.cause.Error()
}

func (e *meantError) Is(target error) bool {
	return target == e.means
}

func (e *meantError) Unwrap() error {
	return e.cause
}

func meaning(err, reason, means error) error {
	if errors.Is(err, reason) {
		return &meantError{cause: err, means: means}
	}
	return err
}

func branchMeaning(err error) error {
	if refused, ok := errors.AsType[*worktree.RefusedError](err); ok && refused.Refusal == worktree.RefusedBranchExists {
		return &meantError{cause: err, means: workplace.ErrBranchExists}
	}
	return err
}
