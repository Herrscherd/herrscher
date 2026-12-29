package compaction

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgecall"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestEachKnownFailureHasItsReasonAndItsHealthText(t *testing.T) {
	tests := []struct {
		err    error
		reason contracts.CompactReason
	}{
		{err: bridgelink.ErrGone, reason: contracts.CompactReasonBridgeGone},
		{err: bridgelink.ErrFull, reason: contracts.CompactReasonTurnQueueFull},
		{err: bridgelink.ErrFullAfterSend, reason: contracts.CompactReasonTurnQueueFullAfterSend},
		{err: bridgelink.ErrStopped, reason: contracts.CompactReasonDemuxStopped},
		{err: ErrNoFactory, reason: contracts.CompactReasonNoCompactorFactory},
		{err: ErrNilCompactor, reason: contracts.CompactReasonNilCompactor},
		{err: ErrNoPlugin, reason: contracts.CompactReasonNoCompactorPlugin},
		{err: historywire.ErrNoHistoryEditor, reason: contracts.CompactReasonNoHistoryPort},
		{err: historywire.ErrHistoryTooLarge, reason: contracts.CompactReasonHistoryTooLarge},
		{err: fmt.Errorf("%w: %w", bridgecall.ErrHistoryTimeout, context.DeadlineExceeded), reason: contracts.CompactReasonHistoryTimeout},
		{err: fmt.Errorf("%w: %w", bridgecall.ErrCompactionTimeout, context.DeadlineExceeded), reason: contracts.CompactReasonCompactionTimeout},
		{err: bridgecall.ErrTooManyEdits, reason: contracts.CompactReasonTooManyEdits},
	}
	for _, tc := range tests {
		t.Run(string(tc.reason), func(t *testing.T) {
			wrapped := fmt.Errorf("stage: %w", tc.err)
			if reason, known := knownReason(wrapped); !known || reason != tc.reason {
				t.Fatalf("knownReason = %q, %t, want %q", reason, known, tc.reason)
			}
			if _, ok := NoteKey(failureClass(wrapped)); !ok {
				t.Fatalf("the class %q has no health text", failureClass(wrapped))
			}
		})
	}
}

func TestAFailureNobodyKnowsIsLoggedAndNotShown(t *testing.T) {
	logger, log := warntest.NewLogger(nil)
	fixture := newRunnerFixture(t, settingsOf(80), failing(errors.New("a private reason")))
	fixture.needs.Log = logger
	fixture.Manual(t.Context())
	failure, payload := fixture.onlyFailure(t)
	if payload.Reason != contracts.CompactReasonUnknown || failure.Notice != nil || strings.Contains(fmt.Sprint(failure.Event.Body), "private") {
		t.Fatalf("failure = %+v, want an unknown reason without the raw error", failure)
	}
	if !strings.Contains(log.String(), "a private reason") {
		t.Fatalf("log = %q, want the raw error", log.String())
	}
}

func TestTheBareFailureSaysOnlyThatItFailed(t *testing.T) {
	fixture := newRunnerFixture(t, settingsOf(80), failing(bridgelink.ErrGone))
	fixture.Manual(t.Context())
	failure, payload := fixture.onlyFailure(t)
	if payload.Reason != contracts.CompactReasonBridgeGone {
		t.Fatalf("reason = %q, want %q", payload.Reason, contracts.CompactReasonBridgeGone)
	}
	bare := eventview.BodyAs[contracts.CompactionFailedEvent](failure.Bare.Body)
	if bare.Reason != "" || bare.Notice != nil || bare.Trigger != contracts.TriggerManual {
		t.Fatalf("bare failure = %+v, want its trigger alone", bare)
	}
}

type invalidArgsNoticeError struct {
	cause error
}

func (e invalidArgsNoticeError) Error() string {
	return "notice with undeclared arguments"
}

func (e invalidArgsNoticeError) Unwrap() error {
	return e.cause
}

func (e invalidArgsNoticeError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeCompactUnavailable, Args: []contracts.Arg{contracts.Text("Bogus", "x")}}
}

func TestAFailureWhoseNoticeDoesNotRenderKeepsItsReason(t *testing.T) {
	fixture := newRunnerFixture(t, settingsOf(80), failing(invalidArgsNoticeError{cause: bridgelink.ErrGone}))
	fixture.Manual(t.Context())
	failure, payload := fixture.onlyFailure(t)
	if failure.Notice != nil || payload.Notice != nil || payload.Reason != contracts.CompactReasonBridgeGone {
		t.Fatalf("failure = %+v with %+v, want the reason of its cause", failure, payload)
	}
}

func TestANoticeIsDeliverableWhenItsCodeAndArgumentsAreKnown(t *testing.T) {
	tests := []struct {
		name   string
		notice contracts.Notice
		want   bool
	}{
		{name: "known", notice: contracts.Notice{Code: contracts.CodeTurnInterrupted}, want: true},
		{name: "no code"},
		{name: "undeclared argument", notice: invalidArgsNoticeError{}.Notice()},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := deliverable(tc.notice); got != tc.want {
				t.Fatalf("deliverable = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestADeliverableNoticeIsNotifiedBesideTheDoneEvent(t *testing.T) {
	result := measured(20_000)
	result.Note = "a note"
	result.Notice = contracts.Notice{Code: contracts.CodeTurnInterrupted}
	fixture := newRunnerFixture(t, settingsOf(80), answering(result))
	fixture.Manual(t.Context())
	if len(fixture.voice.notices) != 1 || fixture.voice.notices[0].Code != contracts.CodeTurnInterrupted {
		t.Fatalf("notices = %+v, want the one of the backend", fixture.voice.notices)
	}
	fallback := eventview.BodyAs[contracts.CompactionDoneEvent](fixture.voice.fallbacks[0].Body)
	if fallback.Notice == nil || fallback.TokensAfter != 20_000 {
		t.Fatalf("fallback = %+v, want the notice and the figures", fixture.voice.fallbacks[0])
	}
	if done := eventview.BodyAs[contracts.CompactionDoneEvent](fixture.onlyDone(t).Body); done.Notice != nil || done.TokensAfter != 20_000 {
		t.Fatalf("done event = %+v, want the figures without the note", done)
	}
}

func TestANoteWithoutNoticeIsPublishedAndNotSaidToTheConversations(t *testing.T) {
	result := measured(20_000)
	result.Note = "a note"
	fixture := newRunnerFixture(t, settingsOf(80), answering(result))
	fixture.Manual(t.Context())
	if len(fixture.voice.published) != 1 || eventview.BodyAs[contracts.StatusTextEvent](fixture.voice.published[0].Body).Text != "a note" {
		t.Fatalf("published = %+v, want the note once, for the readers of the session", fixture.voice.published)
	}
	for _, event := range fixture.voice.events {
		if _, isText := event.Body.(contracts.StatusTextEvent); isText {
			t.Fatalf("said %+v, want the note out of the conversations", event)
		}
	}
}

func TestTheRefusalsNameTheSession(t *testing.T) {
	tests := []struct {
		name string
		err  error
		is   error
		want []string
	}{
		{name: "unsupported", err: unsupported(sessionName, "otherkind"), is: ErrUnsupported, want: []string{`"s1"`, `"otherkind"`}},
		{name: "queue full", err: queueFull(sessionName), is: ErrQueueFull, want: []string{`"s1"`}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if !errors.Is(tc.err, tc.is) {
				t.Fatalf("error = %v, want %v", tc.err, tc.is)
			}
			notice := contracts.NoticeOf(tc.err)
			if notice.Code != contracts.CodeCompactUnavailable || len(notice.Args) != 1 || notice.Args[0].Name() != "Reason" || !deliverable(notice) {
				t.Fatalf("notice = %+v, want compact.unavailable with its reason", notice)
			}
			for _, word := range tc.want {
				if !strings.Contains(tc.err.Error(), word) {
					t.Fatalf("reason = %q, want %s", tc.err, word)
				}
			}
		})
	}
}

func TestTheProgressOfAStageIsSaid(t *testing.T) {
	fixture := newRunnerFixture(t, settingsOf(80), &fakeBridge{})
	report := fixture.progress(t.Context())
	report(backend.Event{})
	report(backend.Event{Detail: "reading"})
	if said := fixture.voice.of(contracts.EventStatus); len(said) != 1 || eventview.Of(said[0]).Text != "reading" {
		t.Fatalf("status events = %+v, want the one with a detail", said)
	}
}

func TestTheUnknownNoteHasNoText(t *testing.T) {
	if key, ok := NoteKey("compaction.from_a_later_version"); ok {
		t.Fatalf("NoteKey = %q, want none", key)
	}
	for _, class := range []string{fellBackNote, unknownFailureNote} {
		if key, ok := NoteKey(class); !ok || key == clitext.Key("") {
			t.Fatalf("the class %q has no health text", class)
		}
	}
}
