package lifecycle

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
)

// Switch is the backend a session is asked to go on with. Without a model of its own, the session keeps the one it has.
type Switch struct {
	Session    string
	Vendor     string
	Cmd        string
	Model      string
	ModelGiven bool
	Handoff    contracts.HandoffMode
}

// Carried says how a switched session goes on with its conversation.
type Carried int

const (
	// CarriedByBackend is a backend that resumes its own conversation.
	CarriedByBackend Carried = iota + 1
	// CarriedNothing is a session that starts afresh, as its caller asked.
	CarriedNothing
	// CarriedByHandoff is a session that was given its earlier turns.
	CarriedByHandoff
	// CarriedUnconfirmed is a session that did not take its earlier turns.
	CarriedUnconfirmed
)

// Switched is a session that runs on another backend.
type Switched struct {
	Carried Carried
	Gap     *ApprovalGap
}

// Switch restarts a session on another backend. The session goes back to the one it had when the new one does not start.
func (d *Desk) Switch(ctx context.Context, wanted Switch) (Switched, error) {
	prior, err := d.find(wanted.Session)
	if err != nil {
		return Switched{}, err
	}
	model := prior.Runtime.Model
	if wanted.ModelGiven {
		model = wanted.Model
	}
	runtime := launch.Runtime{Cmd: wanted.Cmd, CmdGiven: wanted.Cmd != "", Vendor: wanted.Vendor, Model: model}
	if refusal := d.Launches.CheckSwitch(ctx, prior.Runtime, runtime); refusal != nil {
		return Switched{}, refusal
	}
	release, free := d.Claims.Turn(prior.Name)
	if !free {
		return Switched{}, ErrInTurn
	}
	defer release()
	if unsaved := d.Settings.SetRuntime(prior.Name, runtime); unsaved != nil {
		return Switched{}, unsavedUnlessGone(unsaved)
	}
	session, err := d.find(prior.Name)
	if err != nil {
		return Switched{}, err
	}
	soul, err := d.prepareFolder(ctx, session)
	if err != nil {
		return Switched{}, d.abandonSwitch(prior, err)
	}
	if restartErr := d.Processes.Restart(session.Name); restartErr != nil {
		return Switched{}, d.undoRestart(prior, restartErr, d.Settings.RestoreRuntime(prior))
	}
	d.keepSoul(ctx, session.Name, soul)
	return Switched{Carried: d.carry(ctx, session, wanted.Handoff), Gap: d.gapOf(session, nil)}, nil
}

func (d *Desk) carry(ctx context.Context, session Session, handoff contracts.HandoffMode) Carried {
	switch {
	case session.ResumeToken != "":
		return CarriedByBackend
	case handoff == contracts.HandoffNone:
		return CarriedNothing
	case d.Courier.Carry(ctx, session.Name, d.Traces.Turns(session.Name, HandoffDepth), handoff):
		return CarriedByHandoff
	}
	return CarriedUnconfirmed
}

func (d *Desk) prepareFolder(ctx context.Context, session Session) (string, error) {
	soul, err := d.deliverSoul(ctx, session)
	if err == nil {
		return soul, nil
	}
	if !errors.Is(err, ErrFileRefused) && d.needsItsFolder(session, err) {
		return "", err
	}
	d.Log.WarnContext(ctx, "workspace not fully prepared", "session", session.Name, "err", err)
	return session.SoulFingerprint, nil
}

func (d *Desk) deliverSoul(ctx context.Context, session Session) (string, error) {
	soul, unreadable := d.soulOf(session)
	if err := d.Folders.Refresh(ctx, session.Name); err != nil {
		return "", err
	}
	return soul, unreadable
}

func (d *Desk) soulOf(session Session) (string, error) {
	if session.Runtime.Agent == "" || session.Folder == "" {
		return "", nil
	}
	return d.Agents.SoulFingerprint(session.Runtime.Agent)
}

func (d *Desk) keepSoul(ctx context.Context, session, soul string) {
	if err := d.Settings.SetSoulFingerprint(session, soul); err != nil {
		d.Log.WarnContext(ctx, "soul of the session not recorded", "session", session, "err", err)
	}
}

func (d *Desk) refreshFolder(ctx context.Context, session string) error {
	err := d.Folders.Refresh(ctx, session)
	if errors.Is(err, ErrFileRefused) {
		d.Log.WarnContext(ctx, "workspace not fully prepared", "session", session, "err", err)
		return nil
	}
	return err
}

func (d *Desk) needsItsFolder(session Session, err error) bool {
	if errors.Is(err, ErrBackendUndeclared) {
		return true
	}
	return (session.Runtime.Agent != "" || session.Approvals != "") && d.Approvals.Gated(session.Runtime.Vendor)
}

func (d *Desk) abandonSwitch(prior Session, cause error) error {
	if err := d.Settings.RestoreRuntime(prior); err != nil {
		return errors.Join(cause, err)
	}
	return failed(cause, clitext.SessionSwitchPrepareKept, clitext.Params{clitext.ParamName: prior.Name, clitext.ParamVendor: prior.Runtime.Vendor})
}

func (d *Desk) undoRestart(prior Session, restartErr, restoreErr error) error {
	if lost := errors.Join(restoreErr, d.Processes.Restart(prior.Name)); lost != nil {
		return failed(errors.Join(restartErr, lost), clitext.SessionSwitchRestartLost, clitext.Params{clitext.ParamName: prior.Name})
	}
	return failed(restartErr, clitext.SessionSwitchRestartRestored, clitext.Params{clitext.ParamName: prior.Name, clitext.ParamVendor: prior.Runtime.Vendor})
}

// SetEffort restarts a session with another reasoning effort. The session goes back to the one it had when it does not start.
func (d *Desk) SetEffort(ctx context.Context, name, effort string) error {
	release, free := d.Claims.Turn(name)
	if !free {
		return ErrInTurn
	}
	defer release()
	prior, err := d.find(name)
	if err != nil {
		return err
	}
	wanted, err := d.Launches.ChangeEffort(ctx, prior.Runtime, effort)
	if err != nil {
		return err
	}
	if unsaved := d.Settings.SetCommand(name, wanted.Cmd); unsaved != nil {
		return unsavedUnlessGone(unsaved)
	}
	if restartErr := d.Processes.Restart(name); restartErr != nil {
		return d.undoRestart(prior, restartErr, d.Settings.SetCommand(name, prior.Runtime.Cmd))
	}
	return nil
}

func unsavedUnlessGone(err error) error {
	if _, gone := errors.AsType[*roster.NotFoundError](err); gone {
		return err
	}
	return notSaved(err)
}

// SetApprovals changes the approval mode of a session, and says why the session runs without it when nothing holds it.
func (d *Desk) SetApprovals(ctx context.Context, name, mode string) (*ApprovalGap, error) {
	if err := d.Approvals.CheckMode(mode); err != nil {
		return nil, err
	}
	session, err := d.find(name)
	if err != nil {
		return nil, err
	}
	if refusal := d.Approvals.CheckSession(name, session.Runtime.Vendor, mode); refusal != nil {
		return nil, refusal
	}
	if unsaved := d.Settings.SetApprovals(name, mode); unsaved != nil {
		return nil, unsaved
	}
	return d.HookApprovals(ctx, name), nil
}

// HookApprovals writes the approval hook of a session whose mode changed, and says why the session stays without it.
func (d *Desk) HookApprovals(ctx context.Context, name string) *ApprovalGap {
	session, found := d.Sessions.Find(name)
	if !found {
		return nil
	}
	if !d.Approvals.Gated(session.Runtime.Vendor) {
		return &ApprovalGap{Kind: Unenforced, Vendor: session.Runtime.Vendor}
	}
	if session.Runtime.Agent != "" {
		return nil
	}
	if gap := unhooked(session); gap != nil {
		return gap
	}
	if err := d.refreshFolder(ctx, name); err != nil {
		return &ApprovalGap{Kind: HookFailed, Why: err}
	}
	return nil
}
