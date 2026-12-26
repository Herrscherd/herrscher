package lifecycle

import (
	"context"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// Relaunched is a session started again on the soul its agent holds now. ResumesConversation says whether it goes on with the conversation its backend kept.
type Relaunched struct {
	Session             string
	ResumesConversation bool
}

// Relaunch starts a session again in its own folder, on its own host and account, with the soul its agent holds now. The conversation its backend kept goes on with it. A session whose new start fails stays as it was.
func (d *Desk) Relaunch(ctx context.Context, name string) (Relaunched, error) {
	session, err := d.find(name)
	if err != nil {
		return Relaunched{}, err
	}
	if refusal := relaunchRefusal(session, d.Sessions.Parked(name)); refusal != nil {
		return Relaunched{}, refusal
	}
	release, free := d.Claims.Turn(name)
	if !free {
		return Relaunched{}, ErrInTurn
	}
	defer release()
	fingerprint, err := d.Agents.SoulFingerprint(session.Runtime.Agent)
	if err != nil {
		return Relaunched{}, failed(err, clitext.SessionRelaunchPrepareKept, clitext.Params{clitext.ParamName: name})
	}
	if prepareErr := d.prepareFolder(ctx, session); prepareErr != nil {
		return Relaunched{}, failed(prepareErr, clitext.SessionRelaunchPrepareKept, clitext.Params{clitext.ParamName: name})
	}
	if restartErr := d.Processes.Restart(name); restartErr != nil {
		return Relaunched{}, d.undoRestart(session, restartErr, nil)
	}
	if unsaved := d.Settings.SetSoulFingerprint(name, fingerprint); unsaved != nil {
		return Relaunched{}, unsavedUnlessGone(unsaved)
	}
	return Relaunched{Session: name, ResumesConversation: session.ResumeToken != ""}, nil
}

func relaunchRefusal(session Session, queued int) error {
	params := clitext.Params{clitext.ParamName: session.Name}
	if session.Archived {
		return refused(ErrRelaunchArchived, clitext.SessionRelaunchArchived, params)
	}
	if session.Runtime.Agent == "" {
		return refused(ErrRelaunchNoAgent, clitext.SessionRelaunchNoAgent, params)
	}
	if queued > 0 {
		return refused(ErrRelaunchQueued, clitext.SessionRelaunchQueued, params)
	}
	return nil
}
