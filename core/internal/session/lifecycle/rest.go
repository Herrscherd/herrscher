package lifecycle

import (
	"context"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

// Archived is a session put aside, with the channels it left open and how many of its turns wait for its return.
type Archived struct {
	Session  string
	Channels []error
	Kept     int
}

// Renamed is a session that answers to another name. Schedule is the schedule that still opens its session under the old name, empty when there is none. Same is a session asked under the name it already has.
type Renamed struct {
	From     string
	To       string
	Same     bool
	SetAside int
	Left     Leftovers
	Schedule string
}

// Leftovers is what a renamed session left under its old name, and why. Both are nil when everything followed it.
type Leftovers struct {
	Transcript   error
	Participants error
}

// Archive stops a session and puts it aside. Its folder and its transcript stay.
func (d *Desk) Archive(ctx context.Context, name string) (Archived, error) {
	session, err := d.find(name)
	if err != nil {
		return Archived{}, err
	}
	if stopErr := d.Processes.Stop(name); stopErr != nil {
		return Archived{}, stopErr
	}
	archived := Archived{Session: name, Channels: d.Homes.Tidy(ctx, session.conversation())}
	if unsaved := d.Register.Archive(name); unsaved != nil {
		return Archived{}, notSaved(unsaved)
	}
	archived.Kept = d.Sessions.Parked(name)
	return archived, nil
}

// Rename gives a session the name target, and starts it again under it.
func (d *Desk) Rename(ctx context.Context, name, target string) (Renamed, error) {
	if _, err := d.find(name); err != nil {
		return Renamed{}, err
	}
	if target == name {
		return Renamed{From: name, To: name, Same: true}, nil
	}
	if _, taken := d.Sessions.Find(target); taken {
		return Renamed{}, &ExistsError{Name: target}
	}
	if err := d.Processes.Stop(name); err != nil {
		return Renamed{}, err
	}
	unrecorded := closeRecordedUnsaved(ctx, name)
	if unsaved := d.Register.Rename(name, target); unsaved != nil {
		if !unrecorded {
			d.warnIfFailed(d.Processes.Start(name), "start", name)
		}
		return Renamed{}, notSaved(unsaved)
	}
	renamed := Renamed{
		From:     name,
		To:       target,
		SetAside: d.retireProjectionOf(ctx, name),
		Left:     d.Traces.Rename(name, target),
		Schedule: scheduleOwning(d.Sessions.Schedules(), name),
	}
	if !unrecorded {
		d.warnIfFailed(d.Processes.Start(target), "start", target)
	}
	return renamed, nil
}

func scheduleOwning(schedules []schedule.Schedule, session string) string {
	for idx := range schedules {
		if schedules[idx].Agent != "" && schedule.SessionName(schedules[idx]) == session {
			return schedules[idx].Name
		}
	}
	return ""
}

// Reserve holds the folder of an archived session before it is resumed, until the function it returns is called.
func (d *Desk) Reserve(session Session) (func(), error) {
	if !session.Archived {
		return func() {}, nil
	}
	return d.Places.Reserve(session.held())
}

// Resume brings back a session that was archived or paused, and starts it.
func (d *Desk) Resume(ctx context.Context, name string) error {
	session, err := d.find(name)
	if err != nil {
		return err
	}
	if refusal := refuseResume(ctx, name); refusal != nil {
		return refusal
	}
	release, free := d.Claims.Start(name)
	if !free {
		return ErrInTurn
	}
	defer release()
	releaseFolder, err := d.Reserve(session)
	if err != nil {
		return err
	}
	defer releaseFolder()
	if gone := d.admitFolder(session); gone != nil {
		return gone
	}
	room, err := d.roomFor(ctx, session)
	if err != nil {
		return err
	}
	defer room.Release()
	if unsaved := room.Resume(name); unsaved != nil {
		return notSaved(unsaved)
	}
	d.warnIfFailed(d.Processes.Start(name), "start", name)
	return nil
}

func (d *Desk) admitFolder(session Session) error {
	if d.Sessions.FolderGone(session.Name) {
		if unsaved := d.Pauses.Hold(session.Name, pause.WorkdirGone); unsaved != nil {
			return notSaved(unsaved)
		}
		return refused(ErrFolderGone, clitext.SessionWorkdirGone, clitext.Params{clitext.ParamName: session.Name})
	}
	if session.PausedReason != pause.WorkdirGone {
		return nil
	}
	return d.Pauses.Lift(session.Name, pause.WorkdirGone)
}

func (d *Desk) roomFor(ctx context.Context, session Session) (Room, error) {
	if !session.Archived {
		return d.Rooms.Keep(), nil
	}
	if err := d.Projects.CheckSession(ctx, session); err != nil {
		return nil, err
	}
	if err := d.Projects.CheckOn(session.Host, session.Project); err != nil {
		return nil, err
	}
	return d.Rooms.TakeBack(ctx, session.Host)
}
