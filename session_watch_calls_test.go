package main

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/timeline"
)

func watchStart() time.Time {
	return time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
}

func toolStart(seq uint64, id string) daemonlink.Event {
	return watchEvent(seq, "a", contracts.Event{Body: contracts.StatusToolEvent{Text: "read env.go", ToolCall: contracts.ToolCall{ID: id, Tool: "read", Detail: "env.go", State: contracts.ToolCallStarted, At: watchStart()}}})
}

func toolDone(seq uint64, id string, elapsed time.Duration, state contracts.ToolCallState) daemonlink.Event {
	return watchEvent(seq, "a", contracts.Event{Body: contracts.ToolDoneEvent{ToolCall: contracts.ToolCall{ID: id, State: state, At: watchStart().Add(elapsed)}}})
}

func replyDone(seq uint64) daemonlink.Event {
	return watchEvent(seq, "a", contracts.Event{Body: contracts.ReplyEvent{Text: "ok"}})
}

func sessionClosed(seq uint64) daemonlink.Event {
	return watchEvent(seq, "a", contracts.Event{Body: contracts.ClosedEvent{}})
}

func TestFollowSessionRendersToolOutcomeWithoutADuplicateStatus(t *testing.T) {
	out, err := followed(t, false, toolStart(1, "a"), toolDone(2, "a", 1500*time.Millisecond, contracts.ToolCallSucceeded), replyDone(3), sessionClosed(4))
	if err != nil {
		t.Fatal(err)
	}
	line := "  ✓ read env.go · " + clitext.FormatDuration(i18n.English, 1500*time.Millisecond) + " · tokens: 0\n"
	if !strings.Contains(out, line) {
		t.Fatalf("output\n%q\nwant the outcome line\n%q", out, line)
	}
	if n := strings.Count(out, "read env.go"); n != 2 {
		t.Fatalf("\"read env.go\" appears %d times, want 2: the status and the outcome, no third line", n)
	}
}

func TestFollowSessionRendersAFailedCallWithItsError(t *testing.T) {
	failed := watchEvent(2, "a", contracts.Event{Body: contracts.ToolDoneEvent{ToolCall: contracts.ToolCall{ID: "a", State: contracts.ToolCallFailed, At: watchStart().Add(time.Second), Error: "exit 2"}}})
	out, err := followed(t, false, toolStart(1, "a"), failed, replyDone(3), sessionClosed(4))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "  ✗ read env.go · "+clitext.FormatDuration(i18n.English, time.Second)+" · tokens: 0 · reason: exit 2\n") {
		t.Fatalf("output %q does not show the failed call with its error", out)
	}
}

func TestFollowSessionListsUnfinishedCallsAtTheReply(t *testing.T) {
	out, err := followed(t, false, toolStart(1, "a"), replyDone(2), sessionClosed(3))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "  … read env.go · unfinished\n") {
		t.Fatalf("output %q does not list the open call as unfinished", out)
	}
}

func TestFollowSessionKeepsTheBoundNoticeOnce(t *testing.T) {
	events := make([]daemonlink.Event, 0, timeline.MaxCalls+4)
	for i := range timeline.MaxCalls + 2 {
		events = append(events, toolStart(uint64(i+1), strconv.Itoa(i)))
	}
	events = append(events, replyDone(uint64(timeline.MaxCalls+3)), sessionClosed(uint64(timeline.MaxCalls+4)))
	out, err := followed(t, false, events...)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out, "only the first 4096 tool calls"); n != 1 {
		t.Fatalf("bound notice printed %d times, want once", n)
	}
}

func TestFollowSessionJSONCarriesTheToolCall(t *testing.T) {
	out, err := followed(t, true, toolStart(1, "a"), sessionClosed(2))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"tool_call":{"id":"a"`, `"state":"started"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("json output %q lacks %s", out, want)
		}
	}
}

func TestFollowSessionTextMatchesEnglishCatalogueLine(t *testing.T) {
	want := fmt.Sprintf("  ✓ read env.go · %s · tokens: 0", clitext.FormatDuration(i18n.English, 2*time.Second))
	out, err := followed(t, false, toolStart(1, "a"), toolDone(2, "a", 2*time.Second, contracts.ToolCallSucceeded), replyDone(3), sessionClosed(4))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, want+"\n") {
		t.Fatalf("output %q lacks %q", out, want)
	}
}

func TestFollowSessionClosesAnAbandonedTurnsOpenCallAsUnfinished(t *testing.T) {
	out, err := followed(t, false, toolStart(1, "a"), watchEvent(2, "a", contracts.Event{Body: contracts.AbandonedEvent{}}), toolDone(3, "a", time.Second, contracts.ToolCallSucceeded), replyDone(4), sessionClosed(5))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "  … read env.go · unfinished\n") {
		t.Fatalf("output %q does not close the abandoned turn's open call as unfinished", out)
	}
	if strings.Contains(out, "✓ read env.go") {
		t.Fatalf("output %q lets the abandoned turn's call finish in the next turn", out)
	}
}

func TestFollowSessionFinishesACallWhoseDoneComesAfterAGap(t *testing.T) {
	out, err := followed(t, false, toolStart(1, "a"), watchEvent(2, "a", contracts.Event{Body: contracts.GapEvent{Reason: contracts.GapExpired}}), toolStart(3, "a"), toolDone(4, "a", time.Second, contracts.ToolCallSucceeded), replyDone(5), sessionClosed(6))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out, "✓ read env.go"); n != 1 {
		t.Fatalf("output %q finishes the call %d times, want its real done once", out, n)
	}
	if strings.Contains(out, "unfinished") {
		t.Fatalf("output %q lists a call its real done finished as unfinished", out)
	}
}

func TestFollowSessionIgnoresAReplayedDoneOfAFinishedCall(t *testing.T) {
	out, err := followed(t, false, toolStart(1, "a"), toolDone(2, "a", time.Second, contracts.ToolCallSucceeded), watchEvent(3, "a", contracts.Event{Body: contracts.GapEvent{Reason: contracts.GapExpired}}), toolDone(4, "a", time.Second, contracts.ToolCallSucceeded), replyDone(5), sessionClosed(6))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out, "✓ read env.go"); n != 1 {
		t.Fatalf("output %q prints the call's outcome %d times, want once", out, n)
	}
}

func TestFollowSessionListsAGapCallUnfinishedOnlyAtTheReply(t *testing.T) {
	out, err := followed(t, false, toolStart(1, "a"), watchEvent(2, "a", contracts.Event{Body: contracts.GapEvent{Reason: contracts.GapExpired}}), replyDone(3), sessionClosed(4))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out, "  … read env.go · unfinished\n"); n != 1 {
		t.Fatalf("output %q lists the open call as unfinished %d times, want once", out, n)
	}
	if strings.Index(out, "unfinished") < strings.Index(out, "no longer in the daemon's memory") {
		t.Fatalf("output %q lists the call as unfinished before the gap ends, want it at the reply", out)
	}
}

func TestFollowSessionListsItsOpenCallsWhenTheSessionCloses(t *testing.T) {
	out, err := followed(t, false, toolStart(1, "a"), sessionClosed(2))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "  … read env.go · unfinished\n") {
		t.Fatalf("output %q does not list the open call of a closed session as unfinished", out)
	}
}

func TestFollowSessionShowsAReusedIDInTheNextTurn(t *testing.T) {
	out, err := followed(t, false, toolStart(1, "a"), toolDone(2, "a", time.Second, contracts.ToolCallSucceeded), replyDone(3), toolStart(4, "a"), toolDone(5, "a", time.Second, contracts.ToolCallSucceeded), replyDone(6), sessionClosed(7))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out, "✓ read env.go"); n != 2 {
		t.Fatalf("output %q shows the reused call %d times, want once per turn", out, n)
	}
}

func TestFollowSessionPrintsEachConcurrentCallAtItsOwnDone(t *testing.T) {
	out, err := followed(t, false,
		toolStart(1, "a"), toolStart(2, "b"),
		toolDone(3, "b", 2*time.Second, contracts.ToolCallSucceeded),
		toolDone(4, "a", 3*time.Second, contracts.ToolCallSucceeded),
		replyDone(5), sessionClosed(6))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "unfinished") {
		t.Fatalf("output %q lists a call as unfinished, want both finished at their own done", out)
	}
	bLine := "  ✓ read env.go · " + clitext.FormatDuration(i18n.English, 2*time.Second) + " · tokens: 0\n"
	aLine := "  ✓ read env.go · " + clitext.FormatDuration(i18n.English, 3*time.Second) + " · tokens: 0\n"
	bAt, aAt := strings.Index(out, bLine), strings.Index(out, aLine)
	if bAt < 0 || aAt < 0 || bAt > aAt {
		t.Fatalf("output %q, want b's line then a's line, each once", out)
	}
}

func resetEvent(seq uint64) daemonlink.Event {
	return watchEvent(seq, "a", contracts.Event{Body: contracts.ResetEvent{}})
}

func TestFollowSessionKeepsTheCallOpenBeforeAResetUnfinishedAndShowsAReusedID(t *testing.T) {
	out, err := followed(t, false, toolStart(1, "a"), resetEvent(2), toolStart(3, "a"), toolDone(4, "a", time.Second, contracts.ToolCallSucceeded), replyDone(5), sessionClosed(6))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out, "  ✓ read env.go"); n != 1 {
		t.Fatalf("output %q shows the reused call finished %d times, want once", out, n)
	}
	if n := strings.Count(out, "  … read env.go · unfinished\n"); n != 1 {
		t.Fatalf("output %q lists the call open before the reset as unfinished %d times, want once", out, n)
	}
}
