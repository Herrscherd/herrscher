package presence

import (
	"context"
	"fmt"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrWorkdirGone is the refusal to bring back a session whose folder was removed.
var ErrWorkdirGone = localized.NewSentinel(clitext.HostFaultSessionWorkdirGone, "its folder no longer exists, so it cannot be resumed. Close it with force:true to remove it, or restore the folder first")

// Resume brings the session named name back: its folder and a place on its machine are taken before it opens.
func (k *Keeper) Resume(name string) error {
	sess, recorded := k.needs.Sessions.Find(name)
	if !recorded {
		return &roster.NotFoundError{Name: name}
	}
	if err := k.refuseClosing(sess); err != nil {
		return err
	}
	release, err := k.needs.Sessions.ClaimFolder(name)
	if err != nil {
		return err
	}
	defer release()
	if gone := k.admitWorkdir(sess); gone != nil {
		return gone
	}
	waiting, stopWaiting := k.untilStopped()
	defer stopWaiting()
	place, err := k.needs.Sessions.Reserve(waiting, name)
	if err != nil {
		return err
	}
	defer place.Release()
	return k.openStarted(context.Background(), sess, func() error {
		if !sess.Archived {
			return nil
		}
		return place.Reopen()
	})
}

func (k *Keeper) untilStopped() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		select {
		case <-k.needs.Stopped:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, func() {
		cancel()
		<-exited
	}
}

// RestartBridge starts the agent of an open session anew. A session that is not open is left alone.
func (k *Keeper) RestartBridge(name string) error {
	sess, recorded := k.needs.Sessions.Find(name)
	if !recorded {
		return &roster.NotFoundError{Name: name}
	}
	if !k.isLive(name) {
		return nil
	}
	if err := k.refuseClosing(sess); err != nil {
		return err
	}
	return k.needs.Bridges.RestartWithin(sess.Bridge, k.needs.Grace)
}

// RestartWithResume reopens a session on another conversation of its agent.
func (k *Keeper) RestartWithResume(name, conversation string) error {
	sess, recorded := k.needs.Sessions.FindAt(name, conversation)
	if !recorded {
		return &roster.NotFoundError{Name: name}
	}
	if err := k.refuseClosing(sess); err != nil {
		return err
	}
	if err := k.admitWorkdir(sess); err != nil {
		return err
	}
	k.retire(name)
	return k.openStarted(context.Background(), sess, func() error {
		return k.needs.Sessions.KeepConversation(name, conversation)
	})
}

func (k *Keeper) admitWorkdir(sess Session) error {
	if dir, gone := supervisor.MissingDir(sess.Bridge); gone {
		k.HoldWorkdirGone(sess.Name)
		return fmt.Errorf("%s: %w (%s)", sess.Name, ErrWorkdirGone, dir)
	}
	if sess.Paused == pause.WorkdirGone {
		return k.needs.Sessions.Lift(sess.Name, pause.WorkdirGone)
	}
	return nil
}

// HoldWorkdirGone pauses a session because its folder no longer exists.
func (k *Keeper) HoldWorkdirGone(name string) {
	if err := k.needs.Sessions.Hold(name, pause.WorkdirGone); err != nil {
		k.needs.Log.Warn("pause of a session whose folder is gone was not saved", "session", name, "err", err)
	}
}
