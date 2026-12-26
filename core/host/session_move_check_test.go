package host

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestMoveCheckRefusesWhatTheMoveRefusesAndMovesNothing(t *testing.T) {
	tests := []struct {
		name   string
		setup  func(f *moveFixture)
		refuse error
		key    clitext.Key
	}{
		{
			name:   "busy",
			setup:  func(f *moveFixture) { f.deps.claim = func(string) (func(), bool) { return nil, false } },
			refuse: errMoveBusy,
			key:    clitext.HostFaultMoveBusy,
		},
		{
			name: "full",
			setup: func(f *moveFixture) {
				f.deps.reserve = func(context.Context, string) (*state.HostSlot, error) { return nil, fleet.ErrFull }
			},
			refuse: fleet.ErrFull,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
			tt.setup(f)
			err := f.deps.probe(WithLocalOperator(t.Context()), "alpha", "spare")
			if !errors.Is(err, tt.refuse) {
				t.Fatalf("probe = %v, want %v", err, tt.refuse)
			}
			if tt.key != "" && moveReasonKey(err) != string(tt.key) {
				t.Fatalf("reason = %q, want the catalogue key %q", moveReasonKey(err), tt.key)
			}
			if calls := f.log.snapshot(); len(calls) != 0 || len(f.restart) != 0 {
				t.Fatalf("a check touched the session: calls %v, restarts %v", calls, f.restart)
			}
			if sess, _ := f.st.FindSession("alpha"); sess.Host != "" {
				t.Fatalf("a check changed the host to %q", sess.Host)
			}
		})
	}
}

func TestMoveCheckOfAPossibleMoveChangesNothing(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	if err := f.deps.probe(WithLocalOperator(t.Context()), "alpha", "spare"); err != nil {
		t.Fatalf("probe = %v, want the move to be possible", err)
	}
	if calls := f.log.snapshot(); len(calls) != 0 || len(f.restart) != 0 {
		t.Fatalf("a check touched the session: calls %v, restarts %v", calls, f.restart)
	}
	if sess, _ := f.st.FindSession("alpha"); sess.Host != "" {
		t.Fatalf("a check changed the host to %q", sess.Host)
	}
}
