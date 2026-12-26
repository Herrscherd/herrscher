package lifecycle

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// ProjectionRetireBound bounds the wait for the projection lock of a session whose skill projection is retired.
const ProjectionRetireBound = 5 * time.Second

// Closed is a session that is gone, and what its close left behind. Retired is the sentence of the forge, empty when nothing was retired there.
type Closed struct {
	Session  string
	Channels []error
	SetAside int
	Retired  string
}

type retirementSkipped struct{}

// WithoutRetirement marks ctx as a close whose retirement the caller already runs, so the close does not run it twice.
func WithoutRetirement(ctx context.Context) context.Context {
	return context.WithValue(ctx, retirementSkipped{}, true)
}

// Close stops a session, removes its folder and forgets it. It refuses a folder that holds unsaved work unless force is set, and starts the session again.
func (d *Desk) Close(ctx context.Context, name string, force bool) (Closed, error) {
	var closed Closed
	err := GuardClose(ctx, name, func() error {
		var closeErr error
		closed, closeErr = d.close(ctx, name, force)
		return closeErr
	})
	return closed, err
}

func (d *Desk) close(ctx context.Context, name string, force bool) (Closed, error) {
	session, err := d.find(name)
	if err != nil {
		return Closed{}, err
	}
	leaving, err := d.Places.Leave(session.held())
	if err != nil {
		return Closed{}, err
	}
	if stopErr := d.Processes.Stop(name); stopErr != nil {
		return Closed{}, stopErr
	}
	retire := d.planRetirement(ctx, name)
	if removeErr := leaving.Remove(ctx, force); removeErr != nil {
		if !closeRecordedUnsaved(ctx, name) {
			d.warnIfFailed(d.Processes.Start(name), "start", name)
		}
		return Closed{}, removeErr
	}
	closed := Closed{Session: name, Channels: d.Homes.Tidy(ctx, session.conversation())}
	if unsaved := d.Register.Remove(name); unsaved != nil {
		return Closed{}, closeUnsaved(name, unsaved)
	}
	closed.SetAside = d.retireProjectionOf(ctx, name)
	closed.Retired = retire(ctx)
	d.Traces.Erase(name)
	return closed, nil
}

func (d *Desk) planRetirement(ctx context.Context, session string) func(context.Context) string {
	if ctx.Value(retirementSkipped{}) != nil {
		return func(context.Context) string { return "" }
	}
	return d.PlanRetirement(ctx, session)
}

func (d *Desk) retireProjectionOf(ctx context.Context, session string) int {
	bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), ProjectionRetireBound)
	defer cancel()
	setAside, err := d.RetireProjection(bounded, session)
	if err != nil {
		d.Log.WarnContext(ctx, "skill projection of a session not fully retired; the copies it could not set aside stay in place", "session", session, "set_aside", setAside, "err", err)
	}
	return len(setAside)
}

func closeUnsaved(name string, cause error) error {
	return &refusalError{causes: []error{cause, ErrCloseUnsaved}, shown: cause, key: clitext.SessionCloseUnsaved, params: clitext.Params{clitext.ParamName: name}}
}
