package host

import (
	"context"
	"io"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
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

func TestAgreementsLevelReceivesOnlyEndOfTurnReplies(t *testing.T) {
	var quiet, loud []contracts.Event
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "alpha", []Deps{levelRecordingDep("telegram", &quiet), levelRecordingDep("discord", &loud)}, nil, nil, io.Discard)
	d.levels = map[string]string{"telegram": followAgreement}

	d.fanOut(context.Background(), contracts.Event{T: eventwire.EventThinking, Text: "hmm"})
	d.fanOut(context.Background(), contracts.Event{T: eventwire.EventChunk, Text: "par"})
	d.fanOut(context.Background(), contracts.Event{T: eventwire.EventReply, Text: "done", Done: true})

	if got := levelEventTypes(quiet); !slices.Equal(got, []string{eventwire.EventReply}) {
		t.Fatalf("agreements gateway received %v, want only the end-of-turn reply", got)
	}
	if got := levelEventTypes(loud); !slices.Equal(got, []string{eventwire.EventThinking, eventwire.EventChunk, eventwire.EventReply}) {
		t.Fatalf("all-level gateway received %v, want every event", got)
	}
}

func TestAgreementsLevelStillAnnouncesApprovals(t *testing.T) {
	var quiet, loud []contracts.Event
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "alpha", []Deps{levelRecordingDep("telegram", &quiet), levelRecordingDep("discord", &loud)}, nil, nil, io.Discard)
	d.levels = map[string]string{"telegram": followAgreement}

	d.askApproval(context.Background(), "ap-level", approval.Request{Tool: approval.VerbTool, Subject: "session send alpha", Shown: "session send alpha"}, time.Now().Add(time.Minute))

	if !slices.Contains(levelEventTypes(quiet), eventwire.EventApproval) {
		t.Fatalf("agreements gateway received %v, want the approval announced to it", levelEventTypes(quiet))
	}
	if !slices.Contains(levelEventTypes(loud), eventwire.EventApproval) {
		t.Fatalf("all-level gateway received %v, want the approval announced to it", levelEventTypes(loud))
	}
}

func TestAgreementsLevelHoldsPartialReplies(t *testing.T) {
	var quiet []contracts.Event
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "alpha", []Deps{levelRecordingDep("telegram", &quiet)}, nil, nil, io.Discard)
	d.levels = map[string]string{"telegram": followAgreement}

	d.fanOut(context.Background(), contracts.Event{T: eventwire.EventReply, Text: "half"})

	if got := levelEventTypes(quiet); len(got) != 0 {
		t.Fatalf("agreements gateway received a partial reply: %v", got)
	}
}
