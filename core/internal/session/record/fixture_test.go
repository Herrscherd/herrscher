package record

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

const (
	stepReply     = "reply"
	stepInterrupt = "interruption"
	stepSettled   = "settled"
)

type fixture struct {
	*Book

	now       time.Time
	steps     []string
	completed []string
	lines     []Line
	spent     []Spent
	traces    []Trace
	people    []string
	refuse    func(Line) error
	logs      *warntest.Buffer
}

func newFixture() *fixture {
	fx := &fixture{
		now:    time.Date(2026, time.December, 26, 9, 0, 0, 0, time.UTC),
		refuse: func(Line) error { return nil },
		logs:   &warntest.Buffer{},
	}
	fx.Book = New(Needs{
		Model: func() Model {
			return Model{Vendor: "oak", Name: "opal", Price: func(spend contracts.Spend) float64 { return float64(spend.TokensIn) / 1000 }}
		},
		Marks:       fx,
		Write:       fx.write,
		Spend:       func(_ context.Context, spent Spent) { fx.step("spent"); fx.spent = append(fx.spent, spent) },
		Trace:       func(_ context.Context, trace Trace) { fx.step("traced"); fx.traces = append(fx.traces, trace) },
		Participant: func(personID string) { fx.people = append(fx.people, personID) },
		Now:         func() time.Time { return fx.now },
		Log:         slog.New(slog.NewTextHandler(fx.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	return fx
}

func (fx *fixture) step(name string) {
	fx.steps = append(fx.steps, name)
}

func (fx *fixture) write(line Line) error {
	if err := fx.refuse(line); err != nil {
		return err
	}
	fx.lines = append(fx.lines, line)
	fx.step(stepOf(line))
	return nil
}

func stepOf(line Line) string {
	switch {
	case line.Interrupted:
		return stepInterrupt
	case line.Speaker == Agent:
		return stepReply
	}
	return "message"
}

func (fx *fixture) Opened(_ context.Context, turnID, text string) {
	fx.step("opened " + turnID + " " + text)
}

func (fx *fixture) Finished(turnID, token string) {
	fx.step("finished " + turnID + " " + token)
}

func (fx *fixture) Failed(turnID string) {
	fx.step("failed " + turnID)
}

func (fx *fixture) Interrupted(turnID, token string) {
	fx.step("interrupted " + turnID + " " + token)
}

func (fx *fixture) Completed(turnID string, fromSession bool) {
	fx.completed = append(fx.completed, fmt.Sprintf("%s %t", turnID, fromSession))
}

func (fx *fixture) Settled(string) {
	fx.step(stepSettled)
}

func (fx *fixture) finish(ctx context.Context, turn *Turn, event contracts.ReplyEvent) {
	event = turn.End(ctx, event)
	turn.Reply(ctx, event, event.Text)
}

func (fx *fixture) expectSteps(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(fx.steps, want) {
		t.Fatalf("steps = %q, want %q", fx.steps, want)
	}
}

func reply(text string) contracts.ReplyEvent {
	return contracts.ReplyEvent{Text: text}
}

func toolCall(id string, state contracts.ToolCallState) contracts.Event {
	return contracts.Event{Body: contracts.StatusToolEvent{ToolCall: contracts.ToolCall{ID: id, Tool: "bash", State: state}}}
}
