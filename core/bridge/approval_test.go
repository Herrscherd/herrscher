package bridge

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
)

type askRecord struct {
	call   string
	asked  bool
	answer contracts.ApprovalAnswer
}

type askingBackend struct {
	records chan askRecord
}

func (b askingBackend) ask(ctx context.Context, call string) {
	asker, ok := contracts.ApprovalAskerFrom(ctx)
	record := askRecord{call: call, asked: ok}
	if ok {
		record.answer = asker(ctx, contracts.ApprovalRequest{ID: call, Tool: "Bash", Subject: "git push"})
	}
	b.records <- record
}

func (b askingBackend) Respond(ctx context.Context, _ contracts.Prompt, _ func(backend.Event)) (string, error) {
	b.ask(ctx, "respond")
	return "", nil
}

func (b askingBackend) Compact(ctx context.Context, _ backend.CompactRequest, _ func(backend.Event)) (backend.CompactResult, error) {
	b.ask(ctx, "compact")
	return backend.CompactResult{}, errors.New("stop after the asker")
}

func (askingBackend) Close() error { return nil }

func answerAsOperator(t *testing.T, approvals *approvalChannel, event contracts.Event) {
	t.Helper()
	ask, isAsk := event.Body.(contracts.ApprovalAskEvent)
	if !isAsk {
		t.Errorf("event %+v is not an approval request", event)
		return
	}
	approvals.deliver(contracts.Event{Body: contracts.ApprovalAnswerEvent{Answer: contracts.ApprovalAnswer{ID: ask.Request.ID, Decision: contracts.DecisionAllow, Protocol: protocol.Version}}})
}

const testApprovalWait = time.Minute

func newTestChannel(send func(contracts.Event) error) *approvalChannel {
	return newApprovalChannel(testLogger(), send, testApprovalWait)
}

func newChannelUnderOperator(t *testing.T) *approvalChannel {
	t.Helper()
	var approvals *approvalChannel
	approvals = newTestChannel(func(event contracts.Event) error {
		answerAsOperator(t, approvals, event)
		return nil
	})
	return approvals
}

func TestTurnCompactAndTurnEachReceiveTheBridgeAsker(t *testing.T) {
	approvals := newChannelUnderOperator(t)
	records := make(chan askRecord, 3)
	engine := askingBackend{records: records}
	aff := affordances{log: testLogger(), messages: testMessages(), approvals: approvals}
	sink := &recordSink{}
	input := contracts.InputEvent{Text: "une question"}
	event := contracts.Event{Body: input}

	if err := runOneTurn(context.Background(), sink, engine, nil, event, input, nil, nil, aff, nil, i18n.English); err != nil {
		t.Fatalf("first turn: %v", err)
	}
	runCompact(context.Background(), sink, engine, nil, approvals, i18n.English, compactFrame())
	if err := runOneTurn(context.Background(), sink, engine, nil, event, input, nil, nil, aff, nil, i18n.English); err != nil {
		t.Fatalf("second turn: %v", err)
	}

	for _, want := range []string{"respond", "compact", "respond"} {
		record := <-records
		if record.call != want {
			t.Fatalf("call %q, want %q: the calls must reach the backend in order", record.call, want)
		}
		if !record.asked {
			t.Fatalf("%s reached the backend without an approval asker in its context", want)
		}
		if record.answer.ID != want || !record.answer.Allowed() {
			t.Fatalf("%s answer %+v, want the operator's allow for that request", want, record.answer)
		}
	}
}

func TestApprovalChannelAsksWithTheProtocolVersion(t *testing.T) {
	sent := make(chan contracts.Event, 1)
	approvals := newTestChannel(func(event contracts.Event) error {
		sent <- event
		return nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	returned := make(chan struct{})
	go func() {
		defer close(returned)
		approvals.ask(ctx, i18n.English, contracts.ApprovalRequest{ID: "req-7", Tool: "Bash", Subject: "git push"})
	}()
	t.Cleanup(func() {
		cancel()
		<-returned
	})
	event := <-sent
	ask, isAsk := event.Body.(contracts.ApprovalAskEvent)
	if !isAsk {
		t.Fatalf("event %+v is not an approval request", event)
	}
	if ask.Request.Protocol != protocol.Version {
		t.Fatalf("request protocol %d, want %d: the bridge writes its version on every request", ask.Request.Protocol, protocol.Version)
	}
}

func TestApprovalChannelRefusesWithALocalizedReasonWhenTheHubIsGone(t *testing.T) {
	failure := errors.New("hub socket closed")
	approvals := newTestChannel(func(contracts.Event) error { return failure })
	req := contracts.ApprovalRequest{ID: "req-1", Tool: "Bash", Subject: "git push"}

	english := approvals.asker(i18n.English)(context.Background(), req)
	if english.ID != "req-1" || english.Allowed() || !strings.Contains(english.Reason, "hub socket closed") || !strings.Contains(english.Reason, "approval") {
		t.Fatalf("english refusal %+v, want a denial carrying the cause in english", english)
	}
	french := approvals.asker(i18n.French)(context.Background(), req)
	if french.Allowed() || !strings.Contains(french.Reason, "hub socket closed") || !strings.Contains(french.Reason, "approbation") {
		t.Fatalf("french refusal %+v, want a denial carrying the cause in french", french)
	}
}

func TestApprovalChannelRefusesWhenTheTurnEndsBeforeTheAnswer(t *testing.T) {
	approvals := newTestChannel(func(contracts.Event) error { return nil })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	answer := approvals.asker(i18n.English)(ctx, contracts.ApprovalRequest{ID: "req-2", Tool: "Bash", Subject: "git push"})
	if answer.ID != "req-2" || answer.Allowed() {
		t.Fatalf("answer %+v, want a denial once the turn is cancelled", answer)
	}
}

func TestApprovalChannelIgnoresAnswersNobodyAwaits(t *testing.T) {
	approvals := newTestChannel(func(contracts.Event) error { return nil })
	if !approvals.deliver(contracts.Event{Body: contracts.ApprovalAnswerEvent{Answer: contracts.ApprovalAnswer{ID: "nobody", Decision: contracts.DecisionAllow}}}) {
		t.Fatal("an approval answer was not recognised as one")
	}
	if approvals.deliver(contracts.Event{Body: contracts.ChunkEvent{Text: "chunk"}}) {
		t.Fatal("a chunk was taken for an approval answer")
	}
}

func TestApprovalChannelRefusesOnceTheHookWaitIsOver(t *testing.T) {
	approvals := newApprovalChannel(testLogger(), func(contracts.Event) error { return nil }, 10*time.Millisecond)
	answer := approvals.asker(i18n.English)(context.Background(), contracts.ApprovalRequest{ID: "req-3", Tool: "Bash", Subject: "git push"})
	if answer.ID != "req-3" || answer.Allowed() || !strings.Contains(answer.Reason, "10ms") {
		t.Fatalf("answer %+v, want a denial naming the 10ms wait once nobody answered", answer)
	}
}

func TestApprovalChannelRefusesARequestWhoseIDIsAlreadyWaiting(t *testing.T) {
	sent := make(chan contracts.Event, 2)
	approvals := newTestChannel(func(event contracts.Event) error {
		sent <- event
		return nil
	})
	first := make(chan contracts.ApprovalAnswer, 1)
	go func() {
		first <- approvals.asker(i18n.English)(context.Background(), contracts.ApprovalRequest{ID: "req-4", Tool: "Bash", Subject: "git push"})
	}()
	<-sent
	second := approvals.asker(i18n.English)(context.Background(), contracts.ApprovalRequest{ID: "req-4", Tool: "Bash", Subject: "git status"})
	if second.ID != "req-4" || second.Allowed() || !strings.Contains(second.Reason, "same ID") {
		t.Fatalf("second answer %+v, want the same-ID request refused at once", second)
	}
	if len(sent) != 0 {
		t.Fatal("the duplicate request was sent to the hub as well")
	}
	if !approvals.deliver(contracts.Event{Body: contracts.ApprovalAnswerEvent{Answer: contracts.ApprovalAnswer{ID: "req-4", Decision: contracts.DecisionAllow, Protocol: protocol.Version}}}) {
		t.Fatal("the answer was not recognised")
	}
	if answer := <-first; !answer.Allowed() {
		t.Fatalf("the first request got %+v, want its own answer", answer)
	}
}

func TestApprovalChannelKeepsTwoConcurrentRequestsApart(t *testing.T) {
	approvals := newChannelUnderOperator(t)
	answers := make(chan contracts.ApprovalAnswer, 2)
	for _, id := range []string{"req-5", "req-6"} {
		go func() {
			answers <- approvals.asker(i18n.English)(context.Background(), contracts.ApprovalRequest{ID: id, Tool: "Bash", Subject: "git push " + id})
		}()
	}
	seen := make(map[string]bool)
	for range 2 {
		answer := <-answers
		if !answer.Allowed() {
			t.Fatalf("answer %+v, want allowed", answer)
		}
		seen[answer.ID] = true
	}
	if !seen["req-5"] || !seen["req-6"] {
		t.Fatalf("answers went to %v, want each request answered once", seen)
	}
}

func askAgainstAnswer(t *testing.T, answer contracts.ApprovalAnswer) contracts.ApprovalAnswer {
	t.Helper()
	return askAgainstAnswerIn(t, i18n.English, answer)
}

func askAgainstAnswerIn(t *testing.T, lang i18n.Language, answer contracts.ApprovalAnswer) contracts.ApprovalAnswer {
	t.Helper()
	sent := make(chan contracts.Event, 1)
	approvals := newTestChannel(func(event contracts.Event) error {
		sent <- event
		return nil
	})
	result := make(chan contracts.ApprovalAnswer, 1)
	go func() {
		result <- approvals.asker(lang)(context.Background(), contracts.ApprovalRequest{ID: "req-5", Tool: "Bash", Subject: "git push"})
	}()
	<-sent
	approvals.deliver(contracts.Event{Body: contracts.ApprovalAnswerEvent{Answer: answer}})
	return <-result
}

func TestApprovalChannelNeverReadsAnAnswerOfAnotherProtocolAsADecision(t *testing.T) {
	answers := map[string]contracts.ApprovalAnswer{
		"of another version":       {ID: "req-5", Decision: contracts.DecisionAllow, Protocol: protocol.Version + 1},
		"without a protocol field": {ID: "req-5", Decision: contracts.DecisionAllow},
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			got := askAgainstAnswer(t, answer)
			if got.Allowed() || !strings.Contains(got.Reason, "another protocol version") {
				t.Fatalf("answer %+v, want a refusal naming the protocol mismatch: the answer must never be read as a decision", got)
			}
		})
	}
}

func TestApprovalChannelRefusesWithTheInvalidTextWhenTheDaemonRefusesInvalid(t *testing.T) {
	got := askAgainstAnswer(t, contracts.ApprovalAnswer{ID: "req-5", Decision: contracts.DecisionDeny, Refusal: contracts.RefusalInvalid, Protocol: protocol.Version})
	if got.Allowed() || !strings.Contains(got.Reason, "malformed") || !strings.Contains(got.Reason, "another protocol version") {
		t.Fatalf("answer %+v, want a refusal whose text covers a malformed request and another protocol version", got)
	}
}

func TestApprovalChannelRefusesInFrenchWithTheInvalidText(t *testing.T) {
	got := askAgainstAnswerIn(t, i18n.French, contracts.ApprovalAnswer{ID: "req-5", Decision: contracts.DecisionDeny, Refusal: contracts.RefusalInvalid, Protocol: protocol.Version})
	if got.Allowed() || !strings.Contains(got.Reason, "malformée") || !strings.Contains(got.Reason, "autre version du protocole") {
		t.Fatalf("answer %+v, want a french refusal whose text covers a malformed request and another protocol version", got)
	}
}
