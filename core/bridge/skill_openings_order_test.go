package bridge

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/skillopening"
)

type blockingOpeningSink struct {
	entered chan struct{}
	release chan struct{}
}

func (s *blockingOpeningSink) Record(context.Context, []skillopening.Opening) error {
	close(s.entered)
	<-s.release
	return nil
}

type replySink struct {
	replied chan struct{}
}

func (s *replySink) Emit(e contracts.Event) {
	if e.T == eventwire.EventReply && e.Done {
		close(s.replied)
	}
}

type skillCallBackend struct {
	skill string
}

func (b skillCallBackend) Respond(_ context.Context, _ contracts.Prompt, onEvent func(contracts.BackendEvent)) (string, error) {
	if onEvent != nil {
		onEvent(contracts.BackendEvent{Kind: backendKindTool, Tool: "skill", ToolCall: startedSkillToolCall("c1", b.skill)})
		onEvent(contracts.BackendEvent{Kind: backendKindToolDone, ToolCall: finishedSkillToolCall("c1", contracts.ToolCallSucceeded)})
	}
	return "ok", nil
}

func (skillCallBackend) Close() error { return nil }

func TestTheReplyGoesOutWhileTheOpeningRegistryIsStuck(t *testing.T) {
	sink := &blockingOpeningSink{entered: make(chan struct{}), release: make(chan struct{})}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(sink.release) }) }
	t.Cleanup(release)
	replies := &replySink{replied: make(chan struct{})}
	aff := affordances{
		log:       slog.New(slog.DiscardHandler),
		skillSess: &skillSession{provided: map[string]int{"deploy": 1}, projection: Projection{Openings: sink}},
	}
	event := contracts.Event{T: eventwire.EventInput, Text: "go", SessionIncarnation: "inc-1"}
	finished := make(chan error, 1)
	go func() {
		finished <- runOneTurn(context.Background(), replies, skillCallBackend{skill: "deploy"}, stubMemory{}, event, &turnController{}, nil, aff, nil, i18n.Language(0))
	}()
	select {
	case <-replies.replied:
	case <-time.After(5 * time.Second):
		t.Fatal("the reply did not go out while the opening registry was stuck")
	}
	release()
	if err := <-finished; err != nil {
		t.Fatalf("the turn failed: %v", err)
	}
	select {
	case <-sink.entered:
	default:
		t.Fatal("the opening registry was never asked to record the skill opened in the turn")
	}
}

func TestAFailedSyncKeepsTheSkillsItProvided(t *testing.T) {
	s := &skillSession{log: slog.New(slog.DiscardHandler), projection: Projection{Sync: func() (ProjectionReport, error) {
		return ProjectionReport{Provided: map[string]int{"web": 2}}, errors.New("condition unknown")
	}}}
	s.syncProjection()
	if s.provided["web"] != 2 {
		t.Fatalf("provided after a failed sync = %v, want web at version 2 still provided", s.provided)
	}
}
