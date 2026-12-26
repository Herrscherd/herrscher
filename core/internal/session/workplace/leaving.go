package workplace

import (
	"context"
	"errors"
	"log/slog"
	"strconv"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// Held is the folder a session records. Host is empty for this machine. Folder is empty when the session works in the repository itself.
type Held struct {
	Session    string
	Host       string
	Repository string
	Folder     string
	Scratch    bool
}

// Leaving is a folder a session is about to leave, on a machine that answers for it.
type Leaving struct {
	held    Held
	machine Machine
	log     *slog.Logger
}

// Leave prepares the removal of the folder of a session. It refuses a folder that is also the folder of another session.
func (d *Desk) Leave(held Held) (Leaving, error) {
	if holder, shared := d.Sessions.Holding(held.Session, held.Host, held.Folder); shared {
		return Leaving{}, refused(ErrShared, clitext.HostErrWorkspaceShared, clitext.Params{
			clitext.ParamName:  strconv.Quote(held.Session),
			clitext.ParamOwner: strconv.Quote(holder.Session),
			clitext.ParamPath:  strconv.Quote(held.Folder),
			clitext.ParamFrom:  strconv.Quote(holder.Folder),
			clitext.ParamFile:  d.Sessions.File(),
		})
	}
	machine, err := d.Machines.On(held.Host)
	if err != nil {
		return Leaving{}, err
	}
	return Leaving{held: held, machine: machine, log: d.Log}, nil
}

// Remove removes the folder. Without force, a working copy that holds unrecorded work is kept and a DirtyError names its branch.
func (l Leaving) Remove(ctx context.Context, force bool) error {
	if l.held.Folder == "" {
		return nil
	}
	directory := l.machine.Directory(l.held.Repository)
	if l.held.Scratch {
		return l.machine.RemoveScratch(directory, l.held.Folder)
	}
	err := l.machine.Remove(ctx, directory, l.held.Folder, force)
	if err == nil || errors.Is(err, ErrUnmanaged) {
		return err
	}
	branch, unread := l.machine.BranchAt(ctx, l.held.Folder)
	if unread != nil {
		l.log.Warn("worktree branch unreadable", "path", l.held.Folder, "err", unread)
	}
	return &DirtyError{Session: l.held.Session, Branch: branch, Cause: err}
}

// Reserve keeps every other process away from the working copy of a session about to start again, until release is called. A folder on another machine and a scratch folder need no reservation.
func (d *Desk) Reserve(held Held) (func(), error) {
	if held.Host != "" || held.Scratch || held.Folder == "" {
		return func() {}, nil
	}
	machine, err := d.Machines.On(held.Host)
	if err != nil {
		return nil, err
	}
	return reserve(machine, held.Session, held.Folder)
}
