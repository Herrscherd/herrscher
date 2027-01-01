package noticeroute

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestACutTurnStreamStopsOnlyItsPlace(t *testing.T) {
	alpha := Place{Surface: "chat", Project: "alpha"}
	beta := Place{Surface: "chat", Project: "beta"}
	turn := contracts.Notice{Code: contracts.CodeTurnInterrupted}
	policy := Policy{}.WithPlace(alpha, []PlaceSetting{{Stream: StreamTurns, Receives: false}})
	if policy.AdmitsIn(turn, alpha) {
		t.Fatal("a turn notice reached the salon that cut turns")
	}
	if !policy.AdmitsIn(turn, beta) {
		t.Fatal("a turn notice was cut on another project's salon")
	}
}

func TestACutApprovalStreamKeepsOtherNoticesOnThePlace(t *testing.T) {
	place := Place{Surface: "chat", Project: "alpha"}
	policy := Policy{}.WithPlace(place, []PlaceSetting{{Stream: StreamApprovals, Receives: false}})
	reminder := contracts.Notice{Code: contracts.CodeApprovalReminder}
	if policy.AdmitsIn(reminder, place) {
		t.Fatal("an approval reminder reached the salon that cut approvals")
	}
	if !policy.AdmitsIn(contracts.Notice{Code: contracts.CodeSessionChecksRed}, place) {
		t.Fatal("a pull request notice was cut by the approvals stream")
	}
}

func TestTheEventRoutesStillApplyOnTopOfThePlaceCuts(t *testing.T) {
	place := Place{Surface: "chat", Project: "alpha"}
	policy := Policy{}.With(Turn, "chat", false)
	turn := contracts.Notice{Code: contracts.CodeTurnInterrupted}
	if policy.AdmitsIn(turn, place) {
		t.Fatal("a notice cut by the event routes reached a salon that receives turns")
	}
}

func TestAReplyReachesItsOwnSalonEvenWhenMessagesAreCut(t *testing.T) {
	place := Place{Surface: "chat", Project: "alpha"}
	policy := Policy{}.WithPlace(place, []PlaceSetting{{Stream: StreamMessages, Receives: false}})
	if policy.AdmitsReply(place, Origin{}) {
		t.Fatal("a reply without origin reached a cut salon")
	}
	if !policy.AdmitsReply(place, Origin{Surface: "chat", Known: true}) {
		t.Fatal("the reply to a message written from the cut salon was lost")
	}
	if policy.AdmitsReply(place, Origin{Surface: "pager", Known: true}) {
		t.Fatal("a reply to a message from another gateway reached the cut salon")
	}
}

func TestAReplyReachesASalonThatKeepsMessages(t *testing.T) {
	place := Place{Surface: "chat", Project: "alpha"}
	if !(Policy{}).AdmitsReply(place, Origin{}) {
		t.Fatal("a reply was cut by default")
	}
}

func TestWithPlaceSettingTrueRestoresTheStream(t *testing.T) {
	place := Place{Surface: "chat", Project: "alpha"}
	cut := Policy{}.WithPlace(place, []PlaceSetting{{Stream: StreamTurns, Receives: false}})
	restored := cut.WithPlace(place, []PlaceSetting{{Stream: StreamTurns, Receives: true}})
	if !restored.AdmitsStream(StreamTurns, place) {
		t.Fatal("turning a stream back on did not restore it")
	}
	if len(restored.Cut) != 0 {
		t.Fatalf("restored cuts = %v, want none", restored.Cut)
	}
	if cut.AdmitsStream(StreamTurns, place) {
		t.Fatal("WithPlace changed the receiver")
	}
}

func TestAnUnknownStreamIsRefused(t *testing.T) {
	if _, known := ParseStream("replies"); known {
		t.Fatal("replies is not a stream")
	}
	for _, stream := range Streams() {
		if got, known := ParseStream(string(stream)); !known || got != stream {
			t.Fatalf("ParseStream(%q) = %q, %v", stream, got, known)
		}
	}
}
