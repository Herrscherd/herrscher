package voice

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
)

func wordedFailure() compaction.Failure {
	return compaction.Failure{
		Event:  contracts.Event{Body: contracts.CompactionFailedEvent{Reason: "why"}},
		Bare:   contracts.Event{Body: contracts.CompactionFailedEvent{Reason: "bare"}},
		Notice: &contracts.Notice{Code: contracts.CodeCompactUnavailable},
	}
}

func requireFailures(t *testing.T, where string, got []contracts.Event, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s got %+v, want %q", where, got, want)
	}
	for index := range got {
		failure, _ := got[index].Body.(contracts.CompactionFailedEvent)
		if got[index].Body.Type() != contracts.EventCompactionFailed || string(failure.Reason) != want[index] {
			t.Fatalf("%s got %+v, want %q", where, got, want)
		}
	}
}

func awaitNotified(t *testing.T, gateway *noticeScreen) contracts.Notice {
	t.Helper()
	select {
	case notice := <-gateway.notified:
		return notice
	case <-time.After(testWait):
		t.Fatal("the gateway got no notice")
	}
	return contracts.Notice{}
}

func TestAFailureIsPublishedWithNobodyThere(t *testing.T) {
	voice := voiceTo(t)
	voice.Fail(t.Context(), wordedFailure())
	requireFailures(t, "the publication", voice.published, "why")
}

func TestAGatewayThatShowsTheNoticeGetsTheBareFailure(t *testing.T) {
	gateway := newNoticeScreen()
	voice := voiceTo(t, gateway)
	voice.needs.Delivery.Start(t.Context())

	voice.Fail(t.Context(), wordedFailure())

	if notice := awaitNotified(t, gateway); notice.Code != contracts.CodeCompactUnavailable {
		t.Fatalf("notified %+v, want the words of the failure", notice)
	}
	requireFailures(t, "the gateway", gateway.events, "bare")
	requireFailures(t, "the publication", voice.published, "why")
}

func TestAGatewayThatRefusesTheNoticeGetsTheFailureInstead(t *testing.T) {
	gateway := newNoticeScreen()
	gateway.refuse = true
	voice := voiceTo(t, gateway)
	voice.needs.Delivery.Start(t.Context())

	voice.Fail(t.Context(), wordedFailure())

	select {
	case relay := <-voice.needs.Delivery.Relays():
		voice.needs.Delivery.Show(t.Context(), relay, voice.Elsewhere())
	case <-time.After(testWait):
		t.Fatal("the refused notice left no failure to show")
	}
	requireFailures(t, "the gateway", gateway.events, "bare", "why")
	requireFailures(t, "the publication", voice.published, "why")
}

func TestAGatewayWhoseNoticesOverflowGetsTheFailureInstead(t *testing.T) {
	gateway := newNoticeScreen()
	voice := voiceTo(t, gateway)
	room, _ := voice.needs.Audience.First()
	for voice.needs.Delivery.Offer(t.Context(), room, accountNotice(), nil) {
		continue
	}

	voice.Fail(t.Context(), wordedFailure())

	requireFailures(t, "the gateway", gateway.events, "why")
}

func TestAGatewayWithoutNoticesGetsTheFailure(t *testing.T) {
	gateway := &screen{kind: "oak"}
	voice := voiceTo(t, gateway)
	voice.Fail(t.Context(), wordedFailure())
	requireFailures(t, "the gateway", gateway.events, "why")
}

func TestAFailureWithoutWordsIsShownWhole(t *testing.T) {
	gateway := newNoticeScreen()
	voice := voiceTo(t, gateway)
	failure := wordedFailure()
	failure.Notice = nil
	voice.Fail(t.Context(), failure)
	requireFailures(t, "the gateway", gateway.events, "why")
}

func TestQuietHoursShowTheBareFailure(t *testing.T) {
	gateway := newNoticeScreen()
	voice := quietVoiceTo(t, gateway)
	voice.Fail(t.Context(), wordedFailure())
	requireFailures(t, "the gateway", gateway.events, "bare")
	requireFailures(t, "the publication", voice.published, "why")
}

func TestAFailureOfATurnFromElsewhereIsPublishedOnly(t *testing.T) {
	gateway := newNoticeScreen()
	voice := voiceTo(t, gateway)
	voice.Answer(fromElsewhere())
	voice.Fail(t.Context(), wordedFailure())
	requireFailures(t, "the gateway", gateway.events)
	requireFailures(t, "the publication", voice.published, "why")
}
