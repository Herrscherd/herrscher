package lifecycle

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
)

// Opening is the project a session without one asks for. Base is the commit its branch starts from, empty for the usual one.
type Opening struct {
	Session    string
	Project    string
	Repository string
	Base       string
}

// SetProject records the project a session works on. The session keeps its folder and its repository.
func (d *Desk) SetProject(ctx context.Context, name, project string) (Session, error) {
	session, err := d.find(name)
	if err != nil {
		return Session{}, err
	}
	if refusal := d.Projects.CheckMove(ctx, session, project); refusal != nil {
		return Session{}, refusal
	}
	if refusal := d.Projects.CheckOn(session.Host, project); refusal != nil {
		return Session{}, refusal
	}
	changed, err := d.Memberships.Move(ctx, session, project)
	if err != nil {
		return Session{}, err
	}
	if changed {
		d.announceProject(name, project)
	}
	session.Project = project
	return session, nil
}

// OpenProject gives a session that has no project the folder of one, and restarts it there with its conversation.
func (d *Desk) OpenProject(ctx context.Context, wanted Opening) (Session, error) {
	session, err := d.checkOpening(ctx, wanted)
	if err != nil {
		return Session{}, err
	}
	placed, err := d.Places.Place(ctx, workplace.Wanted{Session: session.Name, Host: session.Host, Project: wanted.Project, Repository: wanted.Repository, Base: wanted.Base})
	if err != nil {
		return Session{}, err
	}
	defer placed.Release()
	if attachErr := d.attach(ctx, session, placed); attachErr != nil {
		return Session{}, attachErr
	}
	if !d.Courier.Carry(ctx, session.Name, d.Traces.Turns(session.Name, HandoffDepth), contracts.HandoffFull) {
		d.Log.WarnContext(ctx, "conversation not redelivered", "session", session.Name)
	}
	d.announceProject(session.Name, wanted.Project)
	session.Project, session.Repository, session.Folder = wanted.Project, placed.Repository, placed.Folder
	return session, nil
}

func (d *Desk) checkOpening(ctx context.Context, wanted Opening) (Session, error) {
	session, err := d.find(wanted.Session)
	if err != nil {
		return Session{}, err
	}
	if session.Project != "" {
		return Session{}, &HasProjectError{Session: session.Name, Project: session.Project}
	}
	if !d.Projects.Named(wanted.Project) {
		return Session{}, &workplace.ProjectNameError{Name: wanted.Project}
	}
	if refusal := d.Projects.CheckJoin(ctx, wanted.Project); refusal != nil {
		return Session{}, refusal
	}
	if refusal := checkRefs(wanted.Base, ""); refusal != nil {
		return Session{}, refusal
	}
	return session, d.Projects.CheckOn(session.Host, wanted.Project)
}

func (d *Desk) attach(ctx context.Context, session Session, placed workplace.Placed) error {
	previous, restore, err := d.Memberships.Attach(ctx, session.Name, placed)
	if err != nil {
		return errors.Join(err, d.Places.Undo(ctx, placed))
	}
	if restartErr := d.restartAttached(ctx, session.Name); restartErr != nil {
		if unsaved := restore(); unsaved != nil {
			d.Log.WarnContext(ctx, "open-project revert not recorded", "session", session.Name, "err", unsaved)
		}
		return errors.Join(failed(restartErr, clitext.SessionOpenRestart, clitext.Params{clitext.ParamName: session.Name}), d.Places.Undo(ctx, placed))
	}
	if previous.Scratch {
		d.leaveScratch(ctx, previous)
	}
	return nil
}

func (d *Desk) restartAttached(ctx context.Context, name string) error {
	release, free := d.Claims.Start(name)
	if !free {
		return ErrInTurn
	}
	defer release()
	session, err := d.find(name)
	if err != nil {
		return err
	}
	soul, err := d.prepareFolder(ctx, session)
	if err != nil {
		return err
	}
	if err := d.Processes.Restart(name); err != nil {
		return err
	}
	d.keepSoul(ctx, name, soul)
	return nil
}

func (d *Desk) leaveScratch(ctx context.Context, previous Session) {
	leaving, err := d.Places.Leave(workplace.Held{Session: previous.Name, Host: previous.Host, Folder: previous.Folder, Scratch: true})
	if err == nil {
		err = leaving.Remove(ctx, false)
	}
	if err != nil {
		d.Log.WarnContext(ctx, "home folder not removed", "session", previous.Name, "err", err)
	}
}

func (d *Desk) announceProject(session, project string) {
	notice := contracts.Notice{Code: contracts.CodeSessionProjectSet, Args: []contracts.Arg{contracts.Text("Name", session), contracts.Text("Project", project)}}
	d.ProjectChanged(session, project, notice)
}
