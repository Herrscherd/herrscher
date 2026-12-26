package localreview_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/localreview"
)

func person() localreview.Author { return localreview.Author{Name: "alice"} }

func agent() localreview.Author { return localreview.Author{Name: "worker", Agent: true} }

func noon() time.Time { return time.Date(2026, time.March, 3, 12, 0, 0, 0, time.UTC) }

func noted(t *testing.T, notes localreview.Notes, author localreview.Author) (localreview.Notes, string) {
	t.Helper()
	changed, comment, err := notes.Add(author, localreview.Remark{Path: "core/x.go", Line: 3, Body: "a note"}, noon())
	if err != nil {
		t.Fatal(err)
	}
	return changed, comment.ID
}

func TestARemarkIsRefusedWhenItIsNotOneOnALineOfTheRepository(t *testing.T) {
	cases := map[string]struct {
		remark localreview.Remark
		want   error
	}{
		"no path":            {localreview.Remark{Line: 1, Body: "note"}, localreview.ErrPath},
		"parent folder":      {localreview.Remark{Path: "../secret", Line: 1, Body: "note"}, localreview.ErrPath},
		"absolute path":      {localreview.Remark{Path: "/etc/passwd", Line: 1, Body: "note"}, localreview.ErrPath},
		"path that climbs":   {localreview.Remark{Path: "a/../../b", Line: 1, Body: "note"}, localreview.ErrPath},
		"line zero":          {localreview.Remark{Path: "x.go", Body: "note"}, localreview.ErrLine},
		"negative line":      {localreview.Remark{Path: "x.go", Line: -4, Body: "note"}, localreview.ErrLine},
		"blank text":         {localreview.Remark{Path: "x.go", Line: 1, Body: "   "}, localreview.ErrEmpty},
		"text over the size": {localreview.Remark{Path: "x.go", Line: 1, Body: strings.Repeat("x", localreview.MaxCommentBytes+1)}, localreview.ErrTooLong},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			changed, _, err := localreview.Notes{}.Add(agent(), tc.remark, noon())
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if len(changed.Comments) != 0 || changed.Numbered != 0 {
				t.Errorf("the refused remark was kept: %+v", changed)
			}
		})
	}
}

func TestARemarkIsKeptTrimmedWithItsCleanPath(t *testing.T) {
	remark := localreview.Remark{Path: " core/./x.go ", Line: 3, Body: "  a note\n"}
	_, comment, err := localreview.Notes{}.Add(agent(), remark, noon())
	if err != nil {
		t.Fatal(err)
	}
	if comment.Path != "core/x.go" || comment.Body != "a note" || comment.Line != 3 || !comment.ByAgent || comment.Author != "worker" || !comment.CreatedAt.Equal(noon()) {
		t.Errorf("comment = %+v", comment)
	}
}

func TestEachCommentGetsItsOwnIdentifier(t *testing.T) {
	notes, first := noted(t, localreview.Notes{}, agent())
	_, second := noted(t, notes, person())
	if first != "c1" || second != "c2" {
		t.Errorf("identifiers = %q, %q, want c1 then c2", first, second)
	}
}

func TestCommentsAndRepliesShareOneBound(t *testing.T) {
	notes, comment := noted(t, localreview.Notes{}, person())
	for range localreview.MaxMessages - 1 {
		replied, err := notes.Reply(comment, agent(), "reply", noon())
		if err != nil {
			t.Fatal(err)
		}
		notes = replied
	}
	if _, err := notes.Reply(comment, agent(), "one reply too many", noon()); !errors.Is(err, localreview.ErrLimit) {
		t.Errorf("reply: got %v, want ErrLimit", err)
	}
	remark := localreview.Remark{Path: "x.go", Line: 1, Body: "one comment too many"}
	if _, _, err := notes.Add(agent(), remark, noon()); !errors.Is(err, localreview.ErrLimit) {
		t.Errorf("comment: got %v, want ErrLimit", err)
	}
}

func TestAnAgentAnswersAPersonsThreadButCannotResolveIt(t *testing.T) {
	notes, comment := noted(t, localreview.Notes{}, person())
	replied, err := notes.Reply(comment, agent(), "answer", noon())
	if err != nil {
		t.Fatal(err)
	}
	if replies := replied.Comments[0].Replies; len(replies) != 1 || replies[0].Body != "answer" || !replies[0].ByAgent {
		t.Errorf("replies = %+v, want the agent's answer", replies)
	}
	refused, err := replied.Resolve(comment, agent())
	if !errors.Is(err, localreview.ErrPersonThread) {
		t.Fatalf("got %v, want ErrPersonThread", err)
	}
	if refused.Comments[0].Resolved {
		t.Error("the refused resolution closed the thread")
	}
}

func TestAnUnknownCommentIsRefused(t *testing.T) {
	notes, _ := noted(t, localreview.Notes{}, agent())
	if _, err := notes.Resolve("c999", person()); !errors.Is(err, localreview.ErrMissing) {
		t.Errorf("resolve: got %v, want ErrMissing", err)
	}
	if _, err := notes.Reply("c999", person(), "answer", noon()); !errors.Is(err, localreview.ErrMissing) {
		t.Errorf("reply: got %v, want ErrMissing", err)
	}
}

func TestAResolvedCommentIsKept(t *testing.T) {
	notes, comment := noted(t, localreview.Notes{}, agent())
	resolved, err := notes.Resolve(comment, person())
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved.Comments) != 1 || !resolved.Comments[0].Resolved {
		t.Fatalf("comments = %+v, want the resolved one", resolved.Comments)
	}
	if notes.Comments[0].Resolved {
		t.Error("the notes resolved from were changed too")
	}
}
