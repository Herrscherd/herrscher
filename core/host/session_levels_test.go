package host

import (
	"context"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
)

type levelRecordingGateway struct {
	fakeGateway

	kind string
	got  *[]contracts.Event
}

func (g levelRecordingGateway) Manifest() contracts.Manifest { return contracts.Manifest{Kind: g.kind} }

func (g levelRecordingGateway) Emit(event contracts.Event) { *g.got = append(*g.got, event) }

func levelRecordingDep(kind string, got *[]contracts.Event) Deps {
	return Deps{Gateway: levelRecordingGateway{kind: kind, got: got}}
}

func levelEventTypes(events []contracts.Event) []string {
	var types []string
	for i := range events {
		types = append(types, events[i].T)
	}
	return types
}

func TestAgreementsLevelStillAnnouncesApprovals(t *testing.T) {
	var quiet, loud []contracts.Event
	d := testDriver(driverNeeds{name: "alpha", following: chatHeldToAgreements(levelRecordingDep("chat", &quiet), levelRecordingDep("relay", &loud))})

	prompterOf(d).AskApproval(context.Background(), approvalview.Asked{ID: "ap-level", Request: approval.Request{Tool: approval.VerbTool, Subject: "session send alpha", Shown: "session send alpha"}, Deadline: time.Now().Add(time.Minute)})

	if !slices.Contains(levelEventTypes(quiet), eventwire.EventApproval) {
		t.Fatalf("agreements gateway received %v, want the approval announced to it", levelEventTypes(quiet))
	}
	if !slices.Contains(levelEventTypes(loud), eventwire.EventApproval) {
		t.Fatalf("all-level gateway received %v, want the approval announced to it", levelEventTypes(loud))
	}
}
