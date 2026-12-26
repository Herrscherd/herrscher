package sessionforge

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

func TestHeldEndsBeyondTheLimitAreRefused(t *testing.T) {
	var ends heldEnds
	for i := range heldEndLimit {
		if !ends.hold("session-" + strconv.Itoa(i)) {
			t.Fatalf("end %d was refused under the limit %d", i, heldEndLimit)
		}
	}

	if ends.hold("one-more") {
		t.Fatal("an end beyond the limit was held")
	}
	if !ends.hold("session-0") {
		t.Fatal("a session already held at the limit was refused")
	}
	if held := ends.sorted(); len(held) != heldEndLimit {
		t.Fatalf("held %d ends, want the limit %d", len(held), heldEndLimit)
	}
}

func TestHeldEndsAreSortedAndForgotten(t *testing.T) {
	var ends heldEnds
	for _, name := range []string{"sess-c", "sess-b", "sess-a"} {
		ends.hold(name)
	}

	if got := ends.sorted(); !slices.Equal(got, []string{"sess-a", "sess-b", "sess-c"}) {
		t.Fatalf("held names = %v, want them sorted", got)
	}
	ends.forget("sess-b")
	if got := ends.sorted(); !slices.Equal(got, []string{"sess-a", "sess-c"}) {
		t.Fatalf("held names after forget = %v, want sess-b gone", got)
	}
}

func titleOf(t *testing.T, notice contracts.Notice) (string, bool) {
	t.Helper()
	for _, arg := range notice.Args {
		if arg.Name() != clitext.ParamTitle {
			continue
		}
		title, ok := arg.Value().(string)
		if !ok {
			t.Fatalf("the title is a %T, want a string", arg.Value())
		}
		return title, true
	}
	return "", false
}

func TestAMergedEndNoticeCarriesTheTitle(t *testing.T) {
	notice := endNotice("alpha", forge.PullRequestRecord{Number: 7, State: contracts.PullRequestMerged, Title: "Add the facts"})
	if notice.Code != contracts.CodeSessionPRMerged {
		t.Fatalf("code = %v, want the merged notice", notice.Code)
	}
	if title, ok := titleOf(t, notice); !ok || title != "Add the facts" {
		t.Fatalf("title = %q (present %v), want Add the facts", title, ok)
	}
}

func TestAMergedEndNoticeWithoutTitleLeavesItOut(t *testing.T) {
	notice := endNotice("alpha", forge.PullRequestRecord{Number: 7, State: contracts.PullRequestMerged})
	if _, ok := titleOf(t, notice); ok {
		t.Fatal("a merged notice without a title carries a title argument")
	}
}

func TestAClosedEndNoticeLeavesTheTitleOut(t *testing.T) {
	notice := endNotice("alpha", forge.PullRequestRecord{Number: 7, State: contracts.PullRequestClosed, Title: "Add the facts"})
	if notice.Code != contracts.CodeSessionPRClosed {
		t.Fatalf("code = %v, want the closed notice", notice.Code)
	}
	if _, ok := titleOf(t, notice); ok {
		t.Fatal("a closed notice carries a title argument")
	}
}

func TestAnEndNoticeEscapesTheTitle(t *testing.T) {
	notice := endNotice("alpha", forge.PullRequestRecord{Number: 7, State: contracts.PullRequestMerged, Title: "\x1b[2Jpwned"})
	title, _ := titleOf(t, notice)
	if strings.Contains(title, "\x1b") {
		t.Fatalf("title %q keeps the escape sequence", title)
	}
}
