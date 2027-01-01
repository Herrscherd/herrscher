package noticeroute

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func notice(code contracts.Code) contracts.EventBody {
	return contracts.StatusNoticeEvent{Notice: contracts.Notice{Code: code}}
}

func TestACutTurnStreamStopsOnlyItsPlace(t *testing.T) {
	alpha := Place{Surface: "chat", Project: "alpha"}
	beta := Place{Surface: "chat", Project: "beta"}
	turn := notice(contracts.CodeTurnInterrupted)
	policy := Policy{}.WithPlace(alpha, []PlaceSetting{{Stream: StreamTurns, Receives: false}})
	if policy.AdmitsBody(turn, alpha, Origin{}) {
		t.Fatal("a turn notice reached the salon that cut turns")
	}
	if !policy.AdmitsBody(turn, beta, Origin{}) {
		t.Fatal("a turn notice was cut on another project's salon")
	}
}

func TestACutApprovalStreamKeepsOtherNoticesOnThePlace(t *testing.T) {
	place := Place{Surface: "chat", Project: "alpha"}
	policy := Policy{}.WithPlace(place, []PlaceSetting{{Stream: StreamApprovals, Receives: false}})
	if policy.AdmitsBody(notice(contracts.CodeApprovalReminder), place, Origin{}) {
		t.Fatal("an approval reminder reached the salon that cut approvals")
	}
	if !policy.AdmitsBody(notice(contracts.CodeSessionChecksRed), place, Origin{}) {
		t.Fatal("a pull request notice was cut by the approvals stream")
	}
}

func TestTheEventRoutesStillApplyOnTopOfThePlaceCuts(t *testing.T) {
	place := Place{Surface: "chat", Project: "alpha"}
	policy := Policy{}.With(Turn, "chat", false)
	if policy.AdmitsBody(notice(contracts.CodeTurnInterrupted), place, Origin{}) {
		t.Fatal("a notice cut by the event routes reached a salon that receives turns")
	}
}

func TestEveryMessageKindIsCutWithTheMessagesStream(t *testing.T) {
	place := Place{Surface: "chat", Project: "alpha"}
	policy := Policy{}.WithPlace(place, []PlaceSetting{{Stream: StreamMessages, Receives: false}})
	for _, body := range []contracts.EventBody{
		contracts.ChunkEvent{Text: "a"},
		contracts.ThinkingEvent{Text: "a"},
		contracts.ReplyEvent{Text: "a"},
		contracts.StatusTextEvent{Text: "a"},
		contracts.StatusToolEvent{},
		contracts.ToolDoneEvent{},
		contracts.TodosEvent{},
		contracts.SubagentEvent{},
		contracts.HumanEvent{Text: "a"},
		contracts.InputEvent{Text: "a"},
		contracts.AbandonedEvent{Text: "a"},
		contracts.PausedEvent{},
		contracts.CompactionStartedEvent{},
		contracts.CompactionDoneEvent{},
		contracts.CompactionFailedEvent{},
	} {
		if policy.AdmitsBody(body, place, Origin{}) {
			t.Fatalf("%T reached a salon that cut messages", body)
		}
	}
}

func TestTheClosingAndTheLanguageAreNeverCutByMessages(t *testing.T) {
	place := Place{Surface: "chat", Project: "alpha"}
	policy := Policy{}.WithPlace(place, []PlaceSetting{{Stream: StreamMessages, Receives: false}})
	for _, body := range []contracts.EventBody{
		contracts.ClosedEvent{},
		contracts.LanguageEvent{Language: "fr"},
	} {
		if !policy.AdmitsBody(body, place, Origin{}) {
			t.Fatalf("%T was cut by the messages stream", body)
		}
	}
}

func TestAMessageReachesItsOwnSalonEvenWhenMessagesAreCut(t *testing.T) {
	place := Place{Surface: "chat", Project: "alpha"}
	policy := Policy{}.WithPlace(place, []PlaceSetting{{Stream: StreamMessages, Receives: false}})
	reply := contracts.ReplyEvent{Text: "a"}
	if policy.AdmitsBody(reply, place, Origin{}) {
		t.Fatal("a reply without origin reached a cut salon")
	}
	if !policy.AdmitsBody(reply, place, Origin{Surface: "chat", Known: true}) {
		t.Fatal("the reply to a message written from the cut salon was lost")
	}
	if !policy.AdmitsBody(contracts.ChunkEvent{Text: "a"}, place, Origin{Surface: "chat", Known: true}) {
		t.Fatal("the text of the turn written from the cut salon was lost")
	}
	if policy.AdmitsBody(reply, place, Origin{Surface: "pager", Known: true}) {
		t.Fatal("a reply to a message from another gateway reached the cut salon")
	}
}

func TestAMessageReachesASalonThatKeepsMessages(t *testing.T) {
	place := Place{Surface: "chat", Project: "alpha"}
	if !(Policy{}).AdmitsBody(contracts.ReplyEvent{Text: "a"}, place, Origin{}) {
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

func TestCutsReportsAnyCutOnly(t *testing.T) {
	place := Place{Surface: "chat", Project: "alpha"}
	if (Policy{}).Cuts() {
		t.Fatal("an empty policy reports cuts")
	}
	if !(Policy{}).WithPlace(place, []PlaceSetting{{Stream: StreamTurns}}).Cuts() {
		t.Fatal("a policy with a cut reports none")
	}
}
