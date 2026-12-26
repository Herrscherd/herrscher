package rewind_test

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/checkpoint"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/rewind"
)

func TestTheFilesComeBackAndTheRewindIsUndone(t *testing.T) {
	r := newRig(t)
	r.take("avant")
	r.write(r.repo, "v2\n")

	if err := r.desk.Rewind(t.Context(), source, 1, rewind.Code); err != nil {
		t.Fatal(err)
	}
	r.requireFrame(r.repo, "v1\n")
	if len(r.resumes) != 0 {
		t.Fatalf("bringing the files back restarted %+v", r.resumes)
	}

	if err := r.desk.Undo(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	r.requireFrame(r.repo, "v2\n")
	r.requireFreed()
}

func TestTheConversationComesBackWithoutTheFiles(t *testing.T) {
	r := newRig(t)
	r.says("u1", "u2")
	r.take("avant")
	r.says("u1", "u2", "u3")
	r.write(r.repo, "v2\n")

	if err := r.desk.Rewind(t.Context(), source, 1, rewind.Conversation); err != nil {
		t.Fatal(err)
	}
	r.requireFrame(r.repo, "v2\n")
	r.requireSaid(r.repo, r.requireResumed(source), 2)
	r.requireSaid(r.repo, sourceToken, 3)
	r.requireFreed()
}

func TestTheFilesAndTheConversationComeBackTogether(t *testing.T) {
	r := newRig(t)
	r.says("u1")
	r.take("avant")
	r.says("u1", "u2")
	r.write(r.repo, "v2\n")

	if err := r.desk.Rewind(t.Context(), source, 1, rewind.Both); err != nil {
		t.Fatal(err)
	}
	r.requireFrame(r.repo, "v1\n")
	r.requireSaid(r.repo, r.requireResumed(source), 1)
}

func TestAConversationRewoundToItsStartHasNothingToResume(t *testing.T) {
	r := newRig(t)
	r.hush()
	r.take("avant")

	if err := r.desk.Rewind(t.Context(), source, 1, rewind.Conversation); err != nil {
		t.Fatal(err)
	}
	if token := r.requireResumed(source); token != "" {
		t.Fatalf("resumed on %q, want a conversation that starts afresh", token)
	}
}

func TestTheFilesAreLeftAloneWhenTheConversationCannotComeBack(t *testing.T) {
	r := newRig(t)
	r.says("u1")
	r.take("avant")
	r.write(r.repo, "v2\n")
	r.daemon = false

	if err := r.desk.Rewind(t.Context(), source, 1, rewind.Both); !errors.Is(err, rewind.ErrRewindNeedsDaemon) {
		t.Fatalf("err = %v, want %v", err, rewind.ErrRewindNeedsDaemon)
	}
	r.requireFrame(r.repo, "v2\n")
	r.requireFreed()
}

func TestAConversationThatDoesNotStartAgainIsTold(t *testing.T) {
	r := newRig(t)
	r.says("u1")
	r.take("avant")
	r.resumeErr = errors.New("the bridge is gone")

	if err := r.desk.Rewind(t.Context(), source, 1, rewind.Conversation); !errors.Is(err, r.resumeErr) {
		t.Fatalf("err = %v, want %v", err, r.resumeErr)
	}
	r.requireFreed()
}

func TestASessionInATurnIsNotTouched(t *testing.T) {
	r := newRig(t)
	r.take("avant")
	r.write(r.repo, "v2\n")
	r.busy = true

	if err := r.desk.Rewind(t.Context(), source, 1, rewind.Code); !errors.Is(err, rewind.ErrTurnInFlight) {
		t.Fatalf("rewind = %v, want %v", err, rewind.ErrTurnInFlight)
	}
	if err := r.desk.Undo(t.Context(), source); !errors.Is(err, rewind.ErrTurnInFlight) {
		t.Fatalf("undo = %v, want %v", err, rewind.ErrTurnInFlight)
	}
	r.requireFrame(r.repo, "v2\n")
}

func TestARewindToACheckpointThatDoesNotExistFreesTheSession(t *testing.T) {
	r := newRig(t)
	if err := r.desk.Rewind(t.Context(), source, 4, rewind.Code); !errors.Is(err, checkpoint.ErrNoCheckpoint) {
		t.Fatalf("err = %v, want %v", err, checkpoint.ErrNoCheckpoint)
	}
	r.requireFreed()
}

func TestAScopeIsReadFromItsName(t *testing.T) {
	for _, scope := range rewind.Scopes() {
		if got, err := rewind.ParseScope(string(scope)); err != nil || got != scope {
			t.Errorf("ParseScope(%q) = %q, %v", scope, got, err)
		}
	}
	if _, err := rewind.ParseScope("everything"); !errors.Is(err, rewind.ErrScopeUnknown) {
		t.Fatalf("err = %v, want %v", err, rewind.ErrScopeUnknown)
	}
}
