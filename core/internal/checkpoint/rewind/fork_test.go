package rewind_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/checkpoint/rewind"
)

func TestAForkStartsAtTheCheckpointAndLeavesItsSource(t *testing.T) {
	r := newRig(t)
	r.says("u1")
	r.take("avant")
	r.says("u1", "u2", "u3")
	r.write(r.repo, "v2\n")

	name, err := r.desk.Fork(t.Context(), source, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if name != "alpha-fork" {
		t.Fatalf("the fork is named %q, want alpha-fork", name)
	}
	fork := r.sessions[name]
	r.requireFrame(fork.Worktree, "v1\n")
	r.requireFrame(r.repo, "v2\n")
	r.requireSaid(fork.Dir, r.requireResumed(name), 1)
	r.requireSaid(r.repo, sourceToken, 3)
}

func TestAForkFromBeforeTheFirstMessageStartsWithNothingSaid(t *testing.T) {
	r := newRig(t)
	r.hush()
	r.take("avant")

	name, err := r.desk.Fork(t.Context(), source, 1, "beta")
	if err != nil {
		t.Fatal(err)
	}
	if name != "beta" || len(r.resumes) != 0 {
		t.Fatalf("fork %q resumed %+v, want beta resuming nothing", name, r.resumes)
	}
}

func TestAForkIsRefusedOutsideTheDaemon(t *testing.T) {
	r := newRig(t)
	r.daemon = false
	if _, err := r.desk.Fork(t.Context(), source, 1, ""); !errors.Is(err, rewind.ErrForkNeedsDaemon) {
		t.Fatalf("err = %v, want %v", err, rewind.ErrForkNeedsDaemon)
	}
}

func TestAForkThatIsNotCreatedIsNotDiscarded(t *testing.T) {
	r := newRig(t)
	r.says("u1")
	r.take("avant")
	r.forkErr = errors.New("the name is taken")

	if _, err := r.desk.Fork(t.Context(), source, 1, "beta"); !errors.Is(err, r.forkErr) {
		t.Fatalf("err = %v, want %v", err, r.forkErr)
	}
	if len(r.discarded) != 0 {
		t.Fatalf("discarded %v: the session that bears the name is not ours", r.discarded)
	}
}

func TestAForkThatCannotReachTheCheckpointIsDiscarded(t *testing.T) {
	gone := errors.New("the bridge is gone")
	cases := map[string]struct {
		arrange func(r *rig)
		want    error
	}{
		"no worktree": {arrange: func(r *rig) { r.bare = true }, want: rewind.ErrForkNoWorktree},
		"no resume":   {arrange: func(r *rig) { r.resumeErr = gone }, want: gone},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.says("u1")
			r.take("avant")
			tc.arrange(r)
			if _, err := r.desk.Fork(t.Context(), source, 1, "beta"); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if !slices.Equal(r.discarded, []string{"beta"}) {
				t.Fatalf("discarded %v, want beta", r.discarded)
			}
		})
	}
}
