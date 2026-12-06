package agent

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type trackedAnswer struct {
	hash string
	err  error
}

func slotGate(slot chan struct{}, yielded chan<- struct{}, consent TrackedConsent, questions *TrackedQuestions) TrackedGate {
	return TrackedGate{
		Consent:   consent,
		Questions: questions,
		Pause: func(ctx context.Context, wait func()) bool {
			if yielded != nil {
				yielded <- struct{}{}
			}
			<-slot
			wait()
			select {
			case slot <- struct{}{}:
				return true
			case <-ctx.Done():
				return false
			}
		},
	}
}

func takeSlot(t *testing.T, slot chan struct{}) {
	t.Helper()
	select {
	case slot <- struct{}{}:
	case <-time.After(time.Second):
		t.Fatal("another operation could not take the MCP slot while a question was open")
	}
}

func awaitSignal(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal(what)
	}
}

func awaitAnswer(t *testing.T, ch <-chan trackedAnswer, what string) trackedAnswer {
	t.Helper()
	select {
	case answer := <-ch:
		return answer
	case <-time.After(2 * time.Second):
		t.Fatal(what)
		return trackedAnswer{}
	}
}

func askInBackground(ctx context.Context, wt string, gate TrackedGate, file trackedFile, wanted string) <-chan trackedAnswer {
	done := make(chan trackedAnswer, 1)
	go func() {
		hash, err := askTrackedConsent(ctx, wt, gate, file, wanted)
		done <- trackedAnswer{hash: hash, err: err}
	}()
	return done
}

func TestTrackedQuestionReleasesTheSlotWhileAWaiterWaits(t *testing.T) {
	wt := t.TempDir()
	committed := []byte(`{"committed":true}`)
	trackProviderFile(t, wt, claudeMCPFile, committed)
	file := trackedFile{name: claudeMCPFile, rel: claudeMCPFile}
	wanted := footprintOf([]byte(`{"wanted":true}`))
	questions := &TrackedQuestions{}
	slot := make(chan struct{}, 1)
	takeSlot(t, slot)
	var asks atomic.Int32
	started := make(chan struct{}, 1)
	releaseA := make(chan struct{})
	gateA := slotGate(slot, nil, func(_ context.Context, _ string, _ bool) bool {
		asks.Add(1)
		started <- struct{}{}
		<-releaseA
		return true
	}, questions)
	aDone := askInBackground(context.Background(), wt, gateA, file, wanted)
	awaitSignal(t, started, "the first session was not asked")

	takeSlot(t, slot)
	bYielded := make(chan struct{}, 8)
	gateB := slotGate(slot, bYielded, func(_ context.Context, _ string, _ bool) bool {
		asks.Add(1)
		return false
	}, questions)
	bDone := askInBackground(context.Background(), wt, gateB, file, wanted)
	awaitSignal(t, bYielded, "the waiting session did not give its MCP slot back while it waited")

	takeSlot(t, slot)
	<-slot
	close(releaseA)
	first := awaitAnswer(t, aDone, "the first session did not return")
	if first.err != nil {
		t.Fatalf("the first session = %v, want its answer accepted", first.err)
	}
	<-slot
	second := awaitAnswer(t, bDone, "the waiting session did not return")
	if second.err != nil {
		t.Fatalf("the waiting session = %v, want the shared answer", second.err)
	}
	if second.hash != footprintOf(committed) {
		t.Fatalf("the waiting session accepted hash %q, want the hash on disk", second.hash)
	}
	if got := asks.Load(); got != 1 {
		t.Fatalf("the operator was asked %d times, want one shared question", got)
	}
}

func TestTrackedQuestionSharesTheAnswerOnlyForTheSameContent(t *testing.T) {
	wt := t.TempDir()
	trackProviderFile(t, wt, claudeMCPFile, []byte(`{"committed":true}`))
	file := trackedFile{name: claudeMCPFile, rel: claudeMCPFile}
	wantedFirst := footprintOf([]byte(`{"first":true}`))
	wantedSecond := footprintOf([]byte(`{"second":true}`))
	questions := &TrackedQuestions{}
	slot := make(chan struct{}, 1)
	takeSlot(t, slot)
	var asks atomic.Int32
	started := make(chan struct{}, 1)
	releaseA := make(chan struct{})
	gateA := slotGate(slot, nil, func(_ context.Context, _ string, _ bool) bool {
		asks.Add(1)
		started <- struct{}{}
		<-releaseA
		return true
	}, questions)
	aDone := askInBackground(context.Background(), wt, gateA, file, wantedFirst)
	awaitSignal(t, started, "the first session was not asked")

	takeSlot(t, slot)
	bYielded := make(chan struct{}, 8)
	gateB := slotGate(slot, bYielded, func(_ context.Context, _ string, _ bool) bool {
		asks.Add(1)
		return true
	}, questions)
	bDone := askInBackground(context.Background(), wt, gateB, file, wantedSecond)
	awaitSignal(t, bYielded, "the waiting session did not give its MCP slot back while it waited")

	close(releaseA)
	if first := awaitAnswer(t, aDone, "the first session did not return"); first.err != nil {
		t.Fatalf("the first session = %v", first.err)
	}
	<-slot
	if second := awaitAnswer(t, bDone, "the waiting session did not return"); second.err != nil {
		t.Fatalf("the second session = %v, want its own question answered", second.err)
	}
	if got := asks.Load(); got != 2 {
		t.Fatalf("the operator was asked %d times for two contents, want 2", got)
	}
}

func settledTrackedQuestion(outcome trackedOutcome, asked, wanted string) *trackedQuestion {
	done := make(chan struct{})
	close(done)
	return &trackedQuestion{done: done, asked: asked, wanted: wanted, outcome: outcome}
}

func TestSharedAcceptanceIsNotReusedWhenTheFileChangedDuringTheQuestion(t *testing.T) {
	asked := footprintOf([]byte(`{"committed":true}`))
	changed := footprintOf([]byte(`{"edited by hand":true}`))
	wanted := footprintOf([]byte(`{"wanted":true}`))
	pending := settledTrackedQuestion(outcomeAccepted, asked, wanted)
	hash, settled, err := waitTrackedQuestion(context.Background(), TrackedGate{}, pending, claudeMCPFile, changed, wanted)
	if err != nil || settled || hash != "" {
		t.Fatalf("an acceptance given for another file hash was reused: hash %q, settled %v, err %v", hash, settled, err)
	}
}

func TestSharedRefusalIsTakenForAnyContent(t *testing.T) {
	disk := footprintOf([]byte(`{"committed":true}`))
	pending := settledTrackedQuestion(outcomeRefused, disk, footprintOf([]byte(`{"first":true}`)))
	_, settled, err := waitTrackedQuestion(context.Background(), TrackedGate{}, pending, claudeMCPFile, disk, footprintOf([]byte(`{"second":true}`)))
	if _, ok := errors.AsType[*TrackedFileError](err); !ok || settled {
		t.Fatalf("a refused question for other content = settled %v, err %v, want a TrackedFileError without a new question", settled, err)
	}
}

func TestAbandonedTrackedQuestionDoesNotRefuseTheNextSession(t *testing.T) {
	wt := t.TempDir()
	trackProviderFile(t, wt, claudeMCPFile, []byte(`{"committed":true}`))
	file := trackedFile{name: claudeMCPFile, rel: claudeMCPFile}
	wanted := footprintOf([]byte(`{"wanted":true}`))
	questions := &TrackedQuestions{}
	var asks atomic.Int32
	started := make(chan struct{}, 1)
	ctxA, cancelA := context.WithCancel(context.Background())
	defer cancelA()
	gateA := TrackedGate{
		Consent: func(ctx context.Context, _ string, _ bool) bool {
			asks.Add(1)
			started <- struct{}{}
			<-ctx.Done()
			return false
		},
		Questions: questions,
	}
	aDone := askInBackground(ctxA, wt, gateA, file, wanted)
	awaitSignal(t, started, "the first session was not asked")

	bWaiting := make(chan struct{}, 8)
	gateB := TrackedGate{
		Consent: func(_ context.Context, _ string, _ bool) bool {
			asks.Add(1)
			return true
		},
		Questions: questions,
		Pause: func(_ context.Context, wait func()) bool {
			bWaiting <- struct{}{}
			wait()
			return true
		},
	}
	bDone := askInBackground(context.Background(), wt, gateB, file, wanted)
	awaitSignal(t, bWaiting, "the second session did not wait for the question")

	cancelA()
	first := awaitAnswer(t, aDone, "the abandoned session did not return")
	if _, ok := errors.AsType[*TrackedFileError](first.err); !ok {
		t.Fatalf("the abandoned session = %v, want TrackedFileError", first.err)
	}
	second := awaitAnswer(t, bDone, "the session after the abandoned question did not return")
	if second.err != nil {
		t.Fatalf("the session after an abandoned question = %v, want its own answer", second.err)
	}
	if got := asks.Load(); got != 2 {
		t.Fatalf("the operator was asked %d times, want 2 (the abandoned question and the next one)", got)
	}
}
