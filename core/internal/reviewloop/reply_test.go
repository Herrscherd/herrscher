package reviewloop_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

func TestReplyInvisibleOnTheFirstReadIsRecognisedOnTheNextAndNeverDelivered(t *testing.T) {
	st := stateOnPullRequest(t, path(t))
	recorder := &seedRecorder{accept: true}
	loop, ref := loopOn(t, st, recorder.seed)
	fake := &forgefake.Fake{ThreadPages: [][]contracts.ReviewThread{{forgefake.OwnerThread()}}, HideReplies: true}
	loop.Observe(t.Context(), session, fake, ref)

	reply(t, loop, fake, ref, "done")
	loop.Observe(t.Context(), session, fake, ref)
	if len(recorder.tasks) != 1 {
		t.Fatalf("while the reply is invisible, messages = %d, want 1", len(recorder.tasks))
	}
	if position, _ := st.ReviewPositionOf(session); !hasPending(position, "t1") {
		t.Fatalf("pending = %v, want the reply still waiting", position.Pending)
	}

	fake.HideReplies = false
	fake.Reveal()
	loop.Observe(t.Context(), session, fake, ref)

	if len(recorder.tasks) != 1 {
		t.Fatalf("after the reply became visible, messages = %d, want the reply never delivered", len(recorder.tasks))
	}
	if position, _ := st.ReviewPositionOf(session); len(position.Own) != 1 || len(position.Pending) != 0 {
		t.Fatalf("own = %v, pending = %v, want the reply recognised and no pending left", position.Own, position.Pending)
	}
}

func TestReplyPersistsAcrossARestartAndIsNotDeliveredAgain(t *testing.T) {
	file := path(t)
	st := stateOnPullRequest(t, file)
	first := &seedRecorder{accept: true}
	loop, ref := loopOn(t, st, first.seed)
	fake := &forgefake.Fake{ThreadPages: [][]contracts.ReviewThread{{forgefake.OwnerThread()}}}
	loop.Observe(t.Context(), session, fake, ref)
	reply(t, loop, fake, ref, "done")

	reloaded, err := state.LoadState(file)
	if err != nil {
		t.Fatal(err)
	}
	after := &seedRecorder{accept: true}
	restarted, _ := loopOn(t, reloaded, after.seed)
	restarted.Observe(t.Context(), session, fake, ref)

	if len(after.tasks) != 0 {
		t.Fatalf("messages after restart = %q, want none", after.tasks)
	}
}

func TestReplyRecognisedWithinTheClockMarginOfTheForge(t *testing.T) {
	st := stateOnPullRequest(t, path(t))
	recorder := &seedRecorder{accept: true}
	loop, ref := loopOn(t, st, recorder.seed)
	fake := &forgefake.Fake{ThreadPages: [][]contracts.ReviewThread{{forgefake.OwnerThread()}}, ReplySkew: -30 * time.Second}
	loop.Observe(t.Context(), session, fake, ref)

	reply(t, loop, fake, ref, "done")

	if len(recorder.tasks) != 1 {
		t.Fatalf("messages = %d, want 1: the reply stamped 30 seconds early by the forge came back", len(recorder.tasks))
	}
}

func TestHumanReplyIdenticalToOursBeforeTheMarginIsDelivered(t *testing.T) {
	st := stateOnPullRequest(t, path(t))
	recorder := &seedRecorder{accept: true}
	loop, ref := loopOn(t, st, recorder.seed)
	earlier := time.Now().Add(-10 * time.Minute)
	fake := &forgefake.Fake{ThreadPages: [][]contracts.ReviewThread{{forgefake.Thread(forgefake.CommentAt(forgefake.Member("bob"), "done", earlier))}}}

	reply(t, loop, fake, ref, "done")
	loop.Observe(t.Context(), session, fake, ref)

	if len(recorder.tasks) != 1 || !strings.Contains(recorder.tasks[0], "author: bob") {
		t.Fatalf("messages = %q, want bob's identical reply delivered once", recorder.tasks)
	}
	if strings.Contains(recorder.tasks[0], "author: herrscher") {
		t.Fatalf("the agent's own reply came back in %q", recorder.tasks[0])
	}
}

func TestEvictedOwnRepliesAreNotDeliveredBack(t *testing.T) {
	st := stateOnPullRequest(t, path(t))
	recorder := &seedRecorder{accept: true}
	loop, ref := loopOn(t, st, recorder.seed)
	fake := &forgefake.Fake{ThreadPages: [][]contracts.ReviewThread{{forgefake.OwnerThread()}}}
	loop.Observe(t.Context(), session, fake, ref)

	for i := range reviewloop.MaxOwnReplies + 5 {
		reply(t, loop, fake, ref, fmt.Sprintf("done %d", i))
	}
	loop.Observe(t.Context(), session, fake, ref)

	if len(recorder.tasks) != 1 {
		t.Fatalf("messages = %d, want 1: an evicted reply came back", len(recorder.tasks))
	}
}

func TestReplyKeepsItsPendingEntryWhenAnObserverClaimsFirst(t *testing.T) {
	st := stateOnPullRequest(t, path(t))
	recorder := &seedRecorder{accept: true}
	sessions := &racingStore{Sessions: st, raced: true, before: func() { rivalPending(t, st) }}
	loop, ref := loopOn(t, sessions, recorder.seed)
	fake := &forgefake.Fake{ThreadPages: [][]contracts.ReviewThread{{forgefake.OwnerThread()}}}
	loop.Observe(t.Context(), session, fake, ref)
	sessions.raced = false

	reply(t, loop, fake, ref, "done")

	position, _ := st.ReviewPositionOf(session)
	if len(recorder.tasks) != 1 {
		t.Fatalf("messages = %d, want 1: the reply lost its pending entry to the racing claim", len(recorder.tasks))
	}
	if len(position.Own) != 1 || !hasPending(position, "t7") {
		t.Fatalf("own = %v, pending = %v, want the reply recognised and the rival's entry kept", position.Own, position.Pending)
	}
}

func TestAReplyThatCannotBeRecordedIsRefused(t *testing.T) {
	full := errors.New("disk full")
	cases := map[string]struct {
		sessions func(st *state.State) reviewloop.Sessions
		cause    error
	}{
		"state write fails":      {sessions: func(st *state.State) reviewloop.Sessions { return casStore{Sessions: st, err: full} }, cause: full},
		"position kept changing": {sessions: func(st *state.State) reviewloop.Sessions { return casStore{Sessions: st} }},
		"no such session":        {sessions: func(st *state.State) reviewloop.Sessions { return unknownStore{Sessions: st} }},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			loop, ref := loopOn(t, tc.sessions(stateOnPullRequest(t, path(t))), (&seedRecorder{accept: true}).seed)

			_, err := loop.Expect(session, ref.Number(), ownReply("done"))

			if tc.cause != nil {
				if !errors.Is(err, tc.cause) {
					t.Fatalf("error = %v, want it to wrap %v", err, tc.cause)
				}
				return
			}
			var sentinel localized.SentinelError
			if !errors.As(err, &sentinel) || sentinel.Key() != clitext.SessionPRReplyNotRecorded {
				t.Fatalf("error = %v, want one that says the reply was not recorded", err)
			}
		})
	}
}

func TestForgettingAReplyDropsOnlyItsPendingEntry(t *testing.T) {
	st := stateOnPullRequest(t, path(t))
	loop, ref := loopOn(t, st, (&seedRecorder{accept: true}).seed)
	rivalPending(t, st)
	entry, err := loop.Expect(session, ref.Number(), ownReply("done"))
	if err != nil {
		t.Fatal(err)
	}

	if err := loop.Forget(session, ref.Number(), entry); err != nil {
		t.Fatal(err)
	}

	if position, _ := st.ReviewPositionOf(session); hasPending(position, "t1") {
		t.Fatalf("pending = %v, want the refused reply forgotten", position.Pending)
	}
}
