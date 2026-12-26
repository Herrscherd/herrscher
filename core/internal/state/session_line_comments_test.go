package state

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func personAuthor() LineAuthor {
	return LineAuthor{Name: "alice"}
}

func agentAuthor() LineAuthor {
	return LineAuthor{Name: "worker", Agent: true}
}

func newLineCommentSession(t *testing.T) *State {
	t.Helper()
	st := newTestState(t)
	must(t, st.AddSessionInSlot(Session{Name: "main"}, nil))
	return st
}

func addLineNote(t *testing.T, st *State, author LineAuthor) LineComment {
	t.Helper()
	comment, err := st.AddLineComment("main", author, "core/x.go", 3, "a note", time.Now())
	must(t, err)
	return comment
}

func TestLineCommentRefusesPathsLeavingTheRepository(t *testing.T) {
	st := newLineCommentSession(t)
	for _, path := range []string{"", "../secret", "/etc/passwd", "a/../../b"} {
		_, err := st.AddLineComment("main", agentAuthor(), path, 1, "note", time.Now())
		if !errors.Is(err, ErrLineCommentPath) {
			t.Errorf("path %q: got %v, want ErrLineCommentPath", path, err)
		}
	}
}

func TestLineCommentRefusesANonPositiveLine(t *testing.T) {
	st := newLineCommentSession(t)
	for _, line := range []int{0, -4} {
		_, err := st.AddLineComment("main", agentAuthor(), "x.go", line, "note", time.Now())
		if !errors.Is(err, ErrLineCommentLine) {
			t.Errorf("line %d: got %v, want ErrLineCommentLine", line, err)
		}
	}
}

func TestLineCommentRefusesAnEmptyBody(t *testing.T) {
	st := newLineCommentSession(t)
	_, err := st.AddLineComment("main", agentAuthor(), "x.go", 1, "   ", time.Now())
	if !errors.Is(err, ErrLineCommentEmpty) {
		t.Fatalf("got %v, want ErrLineCommentEmpty", err)
	}
}

func TestLineCommentRefusesAnOversizedBody(t *testing.T) {
	st := newLineCommentSession(t)
	_, err := st.AddLineComment("main", agentAuthor(), "x.go", 1, strings.Repeat("x", MaxLineCommentBytes+1), time.Now())
	if !errors.Is(err, ErrLineCommentBody) {
		t.Fatalf("got %v, want ErrLineCommentBody", err)
	}
}

func TestCommentsAndRepliesShareOneBound(t *testing.T) {
	st := newLineCommentSession(t)
	comment := addLineNote(t, st, personAuthor())
	for range MaxLineMessages - 1 {
		_, err := st.ReplyLineComment("main", comment.ID, agentAuthor(), "reply", time.Now())
		must(t, err)
	}
	_, err := st.ReplyLineComment("main", comment.ID, agentAuthor(), "one reply too many", time.Now())
	if !errors.Is(err, ErrLineCommentLimit) {
		t.Fatalf("reply: got %v, want ErrLineCommentLimit", err)
	}
	_, err = st.AddLineComment("main", agentAuthor(), "x.go", 1, "one comment too many", time.Now())
	if !errors.Is(err, ErrLineCommentLimit) {
		t.Fatalf("comment: got %v, want ErrLineCommentLimit", err)
	}
}

func TestAgentCannotResolveAPersonThreadButCanReply(t *testing.T) {
	st := newLineCommentSession(t)
	comment := addLineNote(t, st, personAuthor())
	_, err := st.ReplyLineComment("main", comment.ID, agentAuthor(), "answer", time.Now())
	must(t, err)
	_, err = st.ResolveLineComment("main", comment.ID, agentAuthor())
	if !errors.Is(err, ErrLineCommentPerson) {
		t.Fatalf("got %v, want ErrLineCommentPerson", err)
	}
}

func TestResolvingAnUnknownCommentIsRefused(t *testing.T) {
	st := newLineCommentSession(t)
	_, err := st.ResolveLineComment("main", "c999", personAuthor())
	if !errors.Is(err, ErrLineCommentMissing) {
		t.Fatalf("got %v, want ErrLineCommentMissing", err)
	}
}

func TestResolvedCommentIsKept(t *testing.T) {
	st := newLineCommentSession(t)
	comment := addLineNote(t, st, agentAuthor())
	resolved, err := st.ResolveLineComment("main", comment.ID, personAuthor())
	must(t, err)
	if !resolved.Resolved {
		t.Fatal("comment not marked resolved")
	}
	sess, ok := st.FindSession("main")
	if !ok || len(sess.LineComments) != 1 || !sess.LineComments[0].Resolved {
		t.Fatalf("session keeps %+v, want the resolved comment", sess.LineComments)
	}
}

func TestSetPreReviewRecordsTheCommit(t *testing.T) {
	st := newLineCommentSession(t)
	must(t, st.SetPreReview("main", PreReview{Commit: "abc123"}))
	sess, _ := st.FindSession("main")
	if sess.PreReview == nil || sess.PreReview.Commit != "abc123" {
		t.Fatalf("pre-review = %+v, want commit abc123", sess.PreReview)
	}
}
