package rewind_test

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/checkpoint"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/rewind"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
)

func TestPointsTellTheFilesChangedUpToTheNextOne(t *testing.T) {
	r := newRig(t)
	r.take("premier")
	r.write(r.repo, "v2\nv2b\n")
	r.take("second")
	r.write(r.repo, "v3\n")

	points, err := r.desk.Points(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 2 || points[0].Text != "premier" || points[0].Turn != "turn of premier" || points[1].Text != "second" {
		t.Fatalf("points = %+v, want premier then second", points)
	}
	if first := points[0].Changes; len(first) != 1 || first[0] != (checkpoint.Change{Path: frame, Added: 2, Removed: 1}) {
		t.Fatalf("premier changed %+v, want what was written before second", first)
	}
	if last := points[1].Changes; len(last) != 1 || last[0] != (checkpoint.Change{Path: frame, Added: 1, Removed: 2}) {
		t.Fatalf("second changed %+v, want what the worktree holds now", last)
	}
}

func TestASessionWithoutItsOwnWorktreeHereHasNoCheckpoints(t *testing.T) {
	worktree := t.TempDir()
	cases := map[string]rewind.Session{
		"no worktree":  {Name: source},
		"scratch":      {Name: source, Worktree: worktree, Scratch: true},
		"another host": {Name: source, Worktree: worktree, Remote: true},
	}
	for name, session := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.sessions[source] = session
			_, listing := r.desk.Points(t.Context(), source)
			_, forking := r.desk.Fork(t.Context(), source, 1, "")
			for action, err := range map[string]error{
				"points": listing,
				"fork":   forking,
				"rewind": r.desk.Rewind(t.Context(), source, 1, rewind.Code),
				"undo":   r.desk.Undo(t.Context(), source),
				"take":   r.desk.Take(t.Context(), session, "turn", "texte"),
			} {
				refusal, typed := errors.AsType[*rewind.NotCheckpointableError](err)
				if !typed || refusal.Name != source || !errors.Is(err, rewind.ErrNotCheckpointable) {
					t.Errorf("%s = %v, want the refusal that names %s", action, err, source)
				}
			}
		})
	}
}

func TestAnUnknownSessionIsRefusedInTheWordsOfItsFinder(t *testing.T) {
	r := newRig(t)
	if _, err := r.desk.Points(t.Context(), "ghost"); !errors.Is(err, errUnknown) {
		t.Fatalf("err = %v, want %v", err, errUnknown)
	}
}

func TestACheckpointKeepsThePositionTheConversationHasReached(t *testing.T) {
	r := newRig(t)
	stale := r.sessions[source]
	stale.ResumeToken = ""
	r.says("u1", "u2")
	if err := r.desk.Take(t.Context(), stale, "turn", "texte"); err != nil {
		t.Fatal(err)
	}
	r.requirePosition("u2")
}

func TestACheckpointIsTakenOfASessionThatWasJustForgotten(t *testing.T) {
	r := newRig(t)
	session := r.sessions[source]
	r.says("u1")
	delete(r.sessions, source)
	if err := r.desk.Take(t.Context(), session, "turn", "texte"); err != nil {
		t.Fatal(err)
	}
	r.sessions[source] = session
	r.requirePosition("u1")
}

func TestACheckpointIsTakenWithoutAPositionWhenTheBackendKeepsNone(t *testing.T) {
	r := newRig(t)
	r.talks = conversation.Store{Backend: "opal", Home: t.TempDir()}
	r.take("texte")

	if err := r.desk.Rewind(t.Context(), source, 1, rewind.Both); !errors.Is(err, rewind.ErrConversationRestore) {
		t.Fatalf("rewind = %v, want %v", err, rewind.ErrConversationRestore)
	}
	if _, err := r.desk.Fork(t.Context(), source, 1, ""); !errors.Is(err, rewind.ErrConversationFork) {
		t.Fatalf("fork = %v, want %v", err, rewind.ErrConversationFork)
	}
	if len(r.sessions) != 1 {
		t.Fatalf("a refused fork left the sessions %v", r.sessions)
	}
}
