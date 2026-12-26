// Package workplace gives each session the folder it works in: a working copy of a repository, a scratch folder, or the repository itself when it is shared. It undoes what it made when the session does not start, and removes the folder when the session closes.
package workplace

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// CloneTimeout bounds the clone of a project into the folder of a new session.
const CloneTimeout = 10 * time.Minute

const undoTimeout = 2 * time.Minute

// Needs is what a Desk works with.
type Needs struct {
	Machines Machines
	Projects Projects
	Sessions Sessions
	Forge    Forge
	Log      *slog.Logger
}

// Desk gives and takes back the folders of the sessions.
type Desk struct {
	Needs
}

// New returns a Desk.
func New(needs Needs) *Desk {
	return &Desk{Needs: needs}
}

// Wanted is the folder asked for a session. Host is empty for this machine. Clone names a repository of the forge that becomes the project. Agent is the agent the session runs, which always works in a folder of its own. Shared asks for the repository itself.
type Wanted struct {
	Session    string
	Host       string
	Project    string
	Repository string
	Clone      string
	Branch     string
	Base       string
	Agent      string
	Shared     bool
	Worktree   string
}

// Placed is the folder a session was given. Folder is empty when the session works in Directory, the repository itself. Asked is the ref its branch had to start from, Base the one it did start from. Release ends the reservation of the folder, once the session records it or gives up.
type Placed struct {
	Session    string
	Project    string
	Repository string
	Directory  string
	Folder     string
	Branch     string
	Asked      string
	Base       string
	Homeless   bool
	Scratch    bool

	machine Machine
	reused  bool
	created Branch
	release func()
}

// RunsIn returns the directory the backend of the session starts in.
func (p Placed) RunsIn() string {
	return cmp.Or(p.Folder, p.Directory)
}

// Release ends the reservation of the folder.
func (p Placed) Release() {
	if p.release != nil {
		p.release()
	}
}

// Place gives a session its folder. When it refuses, nothing it made stays.
func (d *Desk) Place(ctx context.Context, wanted Wanted) (Placed, error) {
	if wanted.Shared && wanted.Agent != "" {
		return Placed{}, &SharedAgentError{Agent: wanted.Agent}
	}
	if wanted.Worktree != "" {
		return d.resume(ctx, wanted)
	}
	machine, err := d.Machines.On(wanted.Host)
	if err != nil {
		return Placed{}, err
	}
	placed, err := d.locate(ctx, machine, wanted)
	if err != nil {
		return Placed{}, err
	}
	if placed.Homeless {
		return d.placeScratch(placed, wanted, copyFailed)
	}
	if ensureErr := machine.Ensure(ctx, placed.Project, placed.Directory); ensureErr != nil {
		return Placed{}, ensureErr
	}
	if wanted.Shared {
		return placed, nil
	}
	placed, err = d.placeCopy(ctx, placed, wanted)
	if err != nil {
		return Placed{}, err
	}
	if placed.Folder != "" || wanted.Agent == "" {
		return placed, nil
	}
	return d.placeAgentScratch(placed, wanted)
}

func (d *Desk) resume(ctx context.Context, wanted Wanted) (Placed, error) {
	if wanted.Host != "" {
		return Placed{}, refused(ErrWorktreeRemote, clitext.SessionCreateWorktreeRemote, clitext.Params{clitext.ParamHost: wanted.Host})
	}
	machine, err := d.Machines.On(wanted.Host)
	if err != nil {
		return Placed{}, err
	}
	placed, err := d.locate(ctx, machine, wanted)
	if err != nil {
		return Placed{}, err
	}
	if placed.Homeless {
		return Placed{}, refused(ErrWorktreeNeedsProject, clitext.SessionCreateWorktreeNeedsProject, nil)
	}
	folder := filepath.Clean(wanted.Worktree)
	release, err := reserve(machine, wanted.Session, folder)
	if err != nil {
		return Placed{}, err
	}
	branch, err := d.takeOver(ctx, machine, placed.Directory, folder, wanted)
	if err != nil {
		release()
		return Placed{}, err
	}
	placed.Folder, placed.Branch, placed.reused, placed.release = folder, branch, true, release
	return placed, nil
}

func (d *Desk) takeOver(ctx context.Context, machine Machine, directory, folder string, wanted Wanted) (string, error) {
	if err := d.refuseTaken(wanted, folder); err != nil {
		return "", err
	}
	if err := machine.Resume(ctx, directory, folder); err != nil {
		return "", notResumable(err, folder)
	}
	branch, err := machine.BranchAt(ctx, folder)
	if err != nil {
		return "", copyFailed(err)
	}
	return branch, nil
}

func (d *Desk) locate(ctx context.Context, machine Machine, wanted Wanted) (Placed, error) {
	project, err := d.project(ctx, machine.Root(), wanted)
	if err != nil {
		return Placed{}, err
	}
	repository, err := d.repository(project, wanted.Repository)
	if err != nil {
		return Placed{}, err
	}
	homeless := project == "" && machine.Root() != "" && !wanted.Shared
	if homeless && wanted.Branch != "" {
		return Placed{}, refused(ErrBranchNeedsProject, clitext.SessionCreateBranchNeedsProject, nil)
	}
	return Placed{
		Session:    wanted.Session,
		Project:    project,
		Repository: repository,
		Directory:  machine.Directory(repository),
		Branch:     cmp.Or(wanted.Branch, machine.SessionBranch(wanted.Session)),
		Asked:      wanted.Base,
		Homeless:   homeless,
		machine:    machine,
	}, nil
}

func (d *Desk) project(ctx context.Context, root string, wanted Wanted) (string, error) {
	if root == "" {
		return wanted.Project, nil
	}
	project := wanted.Project
	if wanted.Clone != "" {
		cloned, err := d.clone(ctx, root, wanted)
		if err != nil {
			return "", err
		}
		project = cloned
	}
	if project != "" && !d.Projects.Named(project) {
		return "", &ProjectNameError{Name: project}
	}
	return project, nil
}

func (d *Desk) clone(ctx context.Context, root string, wanted Wanted) (string, error) {
	if wanted.Host != "" {
		return "", refused(ErrCloneUnsupported, clitext.HostErrCloneUnsupported, clitext.Params{clitext.ParamHost: wanted.Host})
	}
	bounded, cancel := context.WithTimeout(ctx, CloneTimeout)
	defer cancel()
	directory, err := d.Forge.Clone(bounded, wanted.Clone, root)
	switch {
	case err == nil:
		return filepath.Base(directory), nil
	case errors.Is(err, ErrRepositorySpec):
		return "", refused(err, clitext.HostErrRepoSpec, nil)
	case errors.Is(err, contracts.ErrForgeNotConnected):
		return "", refused(err, clitext.HostErrForgeNotConnected, clitext.Params{clitext.ParamForge: d.Forge.ForgeName()})
	}
	return "", failed(err, clitext.HostErrCloneFailed, clitext.Params{})
}

func (d *Desk) repository(project, asked string) (string, error) {
	switch {
	case project != "":
		return d.Projects.Repository(project, asked)
	case asked != "":
		return "", &RepositoryAloneError{Repository: asked}
	}
	return "", nil
}

func (d *Desk) placeScratch(placed Placed, wanted Wanted, explain func(error) error) (Placed, error) {
	if err := d.refuseTaken(wanted, placed.machine.ScratchPath(placed.Directory, wanted.Session)); err != nil {
		return Placed{}, err
	}
	folder, reused, err := placed.machine.Scratch(placed.Directory, wanted.Session)
	if err != nil {
		return Placed{}, explain(err)
	}
	placed.Folder, placed.Scratch, placed.reused = folder, true, placed.reused || reused
	return placed, nil
}

func (d *Desk) placeAgentScratch(placed Placed, wanted Wanted) (Placed, error) {
	scratched, err := d.placeScratch(placed, wanted, func(cause error) error {
		return failed(cause, clitext.HostErrProvisionAgent, clitext.Params{clitext.ParamAgent: wanted.Agent})
	})
	if err != nil {
		placed.Release()
		return Placed{}, err
	}
	return scratched, nil
}

func (d *Desk) placeCopy(ctx context.Context, placed Placed, wanted Wanted) (Placed, error) {
	path := placed.machine.CopyPath(placed.Directory, wanted.Session)
	if err := d.refuseTaken(wanted, path); err != nil {
		return Placed{}, err
	}
	release, err := reserve(placed.machine, wanted.Session, path)
	if err != nil {
		return Placed{}, err
	}
	placed.reused = placed.machine.Exists(ctx, placed.Directory, wanted.Session)
	if wanted.Host == "" && wanted.Base == "" && placed.Project != "" && !placed.reused {
		placed.Asked = d.Projects.StartBase(ctx, placed.Project, placed.Directory)
	}
	checkout, err := placed.machine.Checkout(ctx, Asked{Directory: placed.Directory, Session: wanted.Session, Branch: wanted.Branch, Base: placed.Asked})
	if err != nil {
		release()
		if wanted.Branch != "" && errors.Is(err, ErrBranchExists) {
			return Placed{}, refused(err, clitext.WorktreeBranchExists, clitext.Params{clitext.ParamBranch: strconv.Quote(wanted.Branch)})
		}
		return Placed{}, copyFailed(err)
	}
	placed.Folder, placed.Base, placed.created, placed.release = checkout.Path, checkout.Base, checkout.Created, release
	return placed, nil
}

func (d *Desk) refuseTaken(wanted Wanted, path string) error {
	holder, taken := d.Sessions.Holding(wanted.Session, wanted.Host, path)
	if !taken {
		return nil
	}
	return refused(ErrTaken, clitext.HostErrWorkspaceTaken, clitext.Params{clitext.ParamName: strconv.Quote(wanted.Session), clitext.ParamOwner: strconv.Quote(holder.Session), clitext.ParamPath: strconv.Quote(path)})
}

func reserve(machine Machine, session, path string) (func(), error) {
	release, err := machine.Reserve(path)
	switch {
	case errors.Is(err, ErrReserved):
		return nil, busy(session, path)
	case err != nil:
		return nil, copyFailed(err)
	}
	return release, nil
}

// Undo removes what Place made for a session that does not start. A folder that was there before is kept.
func (d *Desk) Undo(ctx context.Context, placed Placed) error {
	if placed.reused || placed.Folder == "" {
		return nil
	}
	log := d.Log.With("session", placed.Session)
	if placed.Scratch {
		err := placed.machine.RemoveScratch(placed.Directory, placed.Folder)
		if err != nil {
			log.Warn("scratch rollback failed", "err", err)
		}
		return err
	}
	undoing, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
	defer cancel()
	if err := placed.machine.Remove(undoing, placed.Directory, placed.Folder, true); err != nil {
		log.Warn("worktree rollback failed", "err", err)
		if placed.created.Name == "" {
			return err
		}
		return refused(err, clitext.SessionCreateBranchKept, clitext.Params{clitext.ParamBranch: placed.created.Name})
	}
	if placed.created.Name == "" {
		return nil
	}
	if err := placed.machine.DropBranch(undoing, placed.Directory, placed.created); err != nil {
		log.Warn("branch rollback failed", "branch", placed.created.Name, "err", err)
		return err
	}
	return nil
}
