package relocation_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
)

func TestAPartialCopyIsToldWithTheStepThatStopped(t *testing.T) {
	err := &relocation.StoppedError{Stage: &sessionmove.StageError{Stage: sessionmove.StageApply, Err: errStart, Cleanup: errRecord}}
	want := "the session move stopped at apply and the session stays on its origin host: the supervisor could not start the session" +
		" (the destination may hold a partial copy: remove it by hand, the cleanup failed): the state could not be written"
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

func TestAWorktreeIsMadeWhereTheMoveExpectsIt(t *testing.T) {
	const want = "/srv/want"
	for _, tc := range []struct {
		name  string
		path  string
		err   error
		check func(err error) bool
	}{
		{"at its place", want, nil, func(err error) bool { return err == nil }},
		{"not made", "", errNoPlace, func(err error) bool { return errors.Is(err, errNoPlace) }},
		{"no repository", "", nil, func(err error) bool { return errors.Is(err, relocation.ErrNotGit) }},
		{"elsewhere", "/srv/got", nil, func(err error) bool {
			other, found := errors.AsType[*relocation.OtherPathError](err)
			return found && *other == relocation.OtherPathError{Path: "/srv/got", Want: want}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := relocation.CreateAt(t.Context(), want, func(context.Context) (string, error) { return tc.path, tc.err })
			if !tc.check(err) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}
