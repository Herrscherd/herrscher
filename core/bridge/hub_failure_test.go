package bridge

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAFailedTurnHandsItsCauseBack(t *testing.T) {
	sink := &recordSink{}
	err := runOneTurn(context.Background(), sink, errBackend{}, nil, contracts.Event{Body: contracts.InputEvent{Text: "go"}}, contracts.InputEvent{Text: "go"}, &turnController{}, nil, affordances{log: testLogger(), messages: testMessages()}, nil, 0)
	failed, ok := errors.AsType[*TurnFailedError](err)
	if !ok || failed.Err.Error() != "backend exploded" {
		t.Fatalf("runOneTurn error = %v, want the backend failure", err)
	}
}

func TestASuccessfulTurnHandsBackNoError(t *testing.T) {
	sink := &recordSink{}
	err := runOneTurn(context.Background(), sink, fakeBackend{reply: "done"}, nil, contracts.Event{Body: contracts.InputEvent{Text: "go"}}, contracts.InputEvent{Text: "go"}, &turnController{}, nil, affordances{log: testLogger(), messages: testMessages()}, nil, 0)
	if err != nil {
		t.Fatalf("runOneTurn: %v", err)
	}
}

func TestRunUntilClosedReportsAFailedTurn(t *testing.T) {
	in := make(chan contracts.Event, 1)
	in <- contracts.Event{Body: contracts.InputEvent{Text: "go"}}
	close(in)
	out := make(chan contracts.Event, 8)
	err := RunUntilClosed(context.Background(), testLogger(), Session{Channel: "channel", Skills: testSkills()}, func(string) (contracts.Backend, error) { return errBackend{}, nil }, nil, in, out)
	if _, ok := errors.AsType[*TurnFailedError](err); !ok {
		t.Fatalf("RunUntilClosed error = %v, want a TurnFailedError", err)
	}
}

func TestAFailedTurnKeepsWhatTheBackendStreamed(t *testing.T) {
	sink := &recordSink{}
	err := runOneTurn(context.Background(), sink, streamThenFailBackend{}, nil, contracts.Event{Body: contracts.InputEvent{Text: "go"}}, contracts.InputEvent{Text: "go"}, &turnController{}, nil, affordances{log: testLogger(), messages: testMessages()}, nil, 0)
	failed, ok := errors.AsType[*TurnFailedError](err)
	if !ok {
		t.Fatalf("runOneTurn error = %v, want a TurnFailedError", err)
	}
	if got := failed.PartialOutput(); got != "partial answer" {
		t.Fatalf("PartialOutput() = %q, want the text streamed before the failure", got)
	}
}

func TestAFailedTurnJoinsItsDeltasAsTheBackendSentThem(t *testing.T) {
	sink := &recordSink{}
	backend := streamDeltasThenFailBackend{deltas: []string{"Je", " regarde", "."}}
	err := runOneTurn(context.Background(), sink, backend, nil, contracts.Event{Body: contracts.InputEvent{Text: "go"}}, contracts.InputEvent{Text: "go"}, &turnController{}, nil, affordances{log: testLogger(), messages: testMessages()}, nil, 0)
	failed, ok := errors.AsType[*TurnFailedError](err)
	if !ok {
		t.Fatalf("runOneTurn error = %v, want a TurnFailedError", err)
	}
	if got, want := failed.PartialOutput(), "Je regarde."; got != want {
		t.Fatalf("PartialOutput() = %q, want the deltas concatenated as sent: %q", got, want)
	}
}

func TestAFailedTurnWithOnlyBlankDeltasHasNoPartialOutput(t *testing.T) {
	sink := &recordSink{}
	backend := streamDeltasThenFailBackend{deltas: []string{"\n", "  ", "\n"}}
	err := runOneTurn(context.Background(), sink, backend, nil, contracts.Event{Body: contracts.InputEvent{Text: "go"}}, contracts.InputEvent{Text: "go"}, &turnController{}, nil, affordances{log: testLogger(), messages: testMessages()}, nil, 0)
	failed, ok := errors.AsType[*TurnFailedError](err)
	if !ok {
		t.Fatalf("runOneTurn error = %v, want a TurnFailedError", err)
	}
	if got := failed.PartialOutput(); got != "" {
		t.Fatalf("PartialOutput() = %q, want no partial output for blank deltas", got)
	}
}

func TestAResetDropsThePartialOfTheAbandonedAttempt(t *testing.T) {
	sink := &recordSink{}
	err := runOneTurn(context.Background(), sink, streamResetThenFailBackend{}, nil, contracts.Event{Body: contracts.InputEvent{Text: "go"}}, contracts.InputEvent{Text: "go"}, &turnController{}, nil, affordances{log: testLogger(), messages: testMessages()}, nil, 0)
	failed, ok := errors.AsType[*TurnFailedError](err)
	if !ok {
		t.Fatalf("runOneTurn error = %v, want a TurnFailedError", err)
	}
	if got := failed.PartialOutput(); got != "Voici" {
		t.Fatalf("PartialOutput() = %q, want only the retry's text after the reset", got)
	}
}

func TestAFailedTurnIsLoggedAsAWarning(t *testing.T) {
	log, logs := captureLog(t)
	in := make(chan contracts.Event, 1)
	in <- contracts.Event{Body: contracts.InputEvent{Text: "go"}}
	close(in)
	runHubTurns(context.Background(), log, in, &recordSink{}, errBackend{})
	got := logs.String()
	if !strings.Contains(got, "level=WARN") || !strings.Contains(got, "backend turn failed") {
		t.Fatalf("a failed turn must be logged as a warning; got log %q", got)
	}
	if strings.Contains(got, "reply already") {
		t.Fatalf("the warning must not promise that the reply went out, the emission may be dropped at shutdown; got log %q", got)
	}
}

func TestAFailedTurnsReplyCarriesTheFailedOutcome(t *testing.T) {
	sink := &recordSink{}
	err := runOneTurn(context.Background(), sink, errBackend{}, nil, contracts.Event{Body: contracts.InputEvent{Text: "go"}}, contracts.InputEvent{Text: "go"}, &turnController{}, nil, affordances{log: testLogger(), messages: testMessages()}, nil, 0)
	if _, ok := errors.AsType[*TurnFailedError](err); !ok {
		t.Fatalf("runOneTurn error = %v, want a TurnFailedError", err)
	}
	if got := bodyAs[contracts.ReplyEvent](finalReply(t, sink)).Outcome; got != contracts.TurnFailed {
		t.Fatalf("final reply outcome = %q, want %q", got, contracts.TurnFailed)
	}
}

func TestASuccessfulTurnsReplyCarriesNoOutcome(t *testing.T) {
	sink := &recordSink{}
	if err := runOneTurn(context.Background(), sink, fakeBackend{reply: "done"}, nil, contracts.Event{Body: contracts.InputEvent{Text: "go"}}, contracts.InputEvent{Text: "go"}, &turnController{}, nil, affordances{log: testLogger(), messages: testMessages()}, nil, 0); err != nil {
		t.Fatalf("runOneTurn: %v", err)
	}
	if got := bodyAs[contracts.ReplyEvent](finalReply(t, sink)).Outcome; got != "" {
		t.Fatalf("final reply outcome = %q, want none", got)
	}
}

func TestAnInterruptedTurnsReplyCarriesTheInterruptedOutcome(t *testing.T) {
	ctrl := &turnController{}
	sink := &recordSink{}
	be := partialBackend{started: make(chan struct{})}
	result := make(chan error, 1)
	go func() {
		result <- runOneTurn(context.Background(), sink, be, nil, contracts.Event{Body: contracts.InputEvent{Text: "go"}}, contracts.InputEvent{Text: "go"}, ctrl, nil, affordances{log: testLogger(), messages: testMessages()}, nil, 0)
	}()
	<-be.started
	ctrl.interrupt()
	if err := <-result; err != nil {
		t.Fatalf("runOneTurn: %v", err)
	}
	if got := bodyAs[contracts.ReplyEvent](finalReply(t, sink)).Outcome; got != contracts.TurnInterrupted {
		t.Fatalf("final reply outcome = %q, want %q", got, contracts.TurnInterrupted)
	}
}

type silentBackend struct{ started chan struct{} }

func (b silentBackend) Respond(ctx context.Context, _ contracts.Prompt, _ func(contracts.BackendEvent)) (string, error) {
	close(b.started)
	<-ctx.Done()
	return "", ctx.Err()
}

func (silentBackend) Close() error { return nil }

type nilAfterCancelBackend struct{ started chan struct{} }

func (b nilAfterCancelBackend) Respond(ctx context.Context, _ contracts.Prompt, _ func(contracts.BackendEvent)) (string, error) {
	close(b.started)
	<-ctx.Done()
	return "half a thought", nil
}

func (nilAfterCancelBackend) Close() error { return nil }

func interruptTurnAfterStart(t *testing.T, be contracts.Backend, started chan struct{}) (contracts.Event, error) {
	t.Helper()
	ctrl := &turnController{}
	sink := &recordSink{}
	result := make(chan error, 1)
	go func() {
		result <- runOneTurn(context.Background(), sink, be, nil, contracts.Event{Body: contracts.InputEvent{Text: "go"}}, contracts.InputEvent{Text: "go"}, ctrl, nil, affordances{log: testLogger(), messages: testMessages()}, nil, 0)
	}()
	<-started
	ctrl.interrupt()
	err := <-result
	return finalReply(t, sink), err
}

func TestAnInterruptedTurnWithoutOutputStillCarriesTheOutcome(t *testing.T) {
	be := silentBackend{started: make(chan struct{})}
	reply, err := interruptTurnAfterStart(t, be, be.started)
	if err != nil {
		t.Fatalf("runOneTurn: %v", err)
	}
	if bodyAs[contracts.ReplyEvent](reply).Outcome != contracts.TurnInterrupted {
		t.Fatalf("final reply outcome = %q, want %q", bodyAs[contracts.ReplyEvent](reply).Outcome, contracts.TurnInterrupted)
	}
	if textOf(reply) != "" {
		t.Fatalf("an interrupted turn without output must not invent a reply text; got %q", textOf(reply))
	}
}

func TestAnInterruptedTurnThatReturnsNoErrorCarriesTheOutcome(t *testing.T) {
	be := nilAfterCancelBackend{started: make(chan struct{})}
	reply, err := interruptTurnAfterStart(t, be, be.started)
	if err != nil {
		t.Fatalf("runOneTurn: %v", err)
	}
	if bodyAs[contracts.ReplyEvent](reply).Outcome != contracts.TurnInterrupted {
		t.Fatalf("final reply outcome = %q, want %q", bodyAs[contracts.ReplyEvent](reply).Outcome, contracts.TurnInterrupted)
	}
	if textOf(reply) != "half a thought" {
		t.Fatalf("partial output must survive the interrupt; got %q", textOf(reply))
	}
}

func finalReply(t *testing.T, sink *recordSink) contracts.Event {
	t.Helper()
	if len(sink.events) == 0 {
		t.Fatal("no event emitted")
	}
	last := sink.events[len(sink.events)-1]
	if !isDone(last) {
		t.Fatalf("last event Done = false, want the terminal reply")
	}
	return last
}

func TestAnInterruptedTurnIsNotLoggedAsAFailure(t *testing.T) {
	log, logs := captureLog(t)
	ctrl := &turnController{}
	sink := &recordSink{}
	in := make(chan contracts.Event)
	be := partialBackend{started: make(chan struct{})}

	done := make(chan struct{})
	go func() {
		runHubTurnsCtl(context.Background(), in, sink, be, nil, ctrl, affordances{log: log, messages: newBridgeMessages(log)}, nil)
		close(done)
	}()

	in <- contracts.Event{Body: contracts.InputEvent{Text: "go"}}
	<-be.started
	ctrl.interrupt()
	close(in)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("interrupt did not cancel the in-flight turn")
	}
	if got := logs.String(); strings.Contains(got, "backend turn failed") {
		t.Fatalf("an interrupted turn is the operator's choice, not a failure; got log %q", got)
	}
}

func TestACancelledHubIsNotLoggedAsAFailedTurn(t *testing.T) {
	log, logs := captureLog(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctrl := &turnController{}
	in := make(chan contracts.Event)
	be := partialBackend{started: make(chan struct{})}

	done := make(chan struct{})
	go func() {
		runHubTurnsCtl(ctx, in, &recordSink{}, be, nil, ctrl, affordances{log: log, messages: newBridgeMessages(log)}, nil)
		close(done)
	}()

	in <- contracts.Event{Body: contracts.InputEvent{Text: "go"}}
	<-be.started
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("cancelling the hub did not end its turn loop")
	}
	if got := logs.String(); strings.Contains(got, "backend turn failed") {
		t.Fatalf("a turn cut short by the daemon stopping is not a failure, nothing must be logged as one; got log %q", got)
	}
}

func TestAFailureWhileTheHubStopsIsKeptAtInfo(t *testing.T) {
	log, logs := captureLog(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctrl := &turnController{}
	in := make(chan contracts.Event)
	be := cancelThenFailBackend{cancel: cancel, cause: errors.New("vendor boom")}

	done := make(chan struct{})
	go func() {
		runHubTurnsCtl(ctx, in, &recordSink{}, be, nil, ctrl, affordances{log: log, messages: newBridgeMessages(log)}, nil)
		close(done)
	}()

	in <- contracts.Event{Body: contracts.InputEvent{Text: "go"}}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the hub did not end after its turn failed")
	}
	got := logs.String()
	if strings.Contains(got, "WARN") {
		t.Fatalf("a turn failing while the hub stops must not be a warning, got log %q", got)
	}
	if !strings.Contains(got, "backend turn ended by hub shutdown") || !strings.Contains(got, "vendor boom") {
		t.Fatalf("the failure must stay in the log at info level with its error, got log %q", got)
	}
}

type cancelThenFailBackend struct {
	cancel context.CancelFunc
	cause  error
}

func (b cancelThenFailBackend) Respond(_ context.Context, _ contracts.Prompt, _ func(contracts.BackendEvent)) (string, error) {
	b.cancel()
	return "", b.cause
}
func (cancelThenFailBackend) Close() error { return nil }

type streamDeltasThenFailBackend struct{ deltas []string }

func (b streamDeltasThenFailBackend) Respond(_ context.Context, _ contracts.Prompt, onEvent func(contracts.BackendEvent)) (string, error) {
	for _, delta := range b.deltas {
		onEvent(contracts.BackendEvent{Kind: backendKindText, Detail: delta})
	}
	return "", errors.New("refused by the vendor")
}
func (streamDeltasThenFailBackend) Close() error { return nil }

type streamThenFailBackend struct{}

func (streamThenFailBackend) Respond(_ context.Context, _ contracts.Prompt, onEvent func(contracts.BackendEvent)) (string, error) {
	onEvent(contracts.BackendEvent{Kind: backendKindText, Detail: "partial answer"})
	return "refused by the vendor", errors.New("refused by the vendor")
}
func (streamThenFailBackend) Close() error { return nil }

type streamResetThenFailBackend struct{}

func (streamResetThenFailBackend) Respond(_ context.Context, _ contracts.Prompt, onEvent func(contracts.BackendEvent)) (string, error) {
	onEvent(contracts.BackendEvent{Kind: backendKindText, Detail: "Je regarde."})
	onEvent(contracts.BackendEvent{Kind: backendKindReset})
	onEvent(contracts.BackendEvent{Kind: backendKindText, Detail: "Voici"})
	return "", errors.New("refused by the vendor")
}
func (streamResetThenFailBackend) Close() error { return nil }
