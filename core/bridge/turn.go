package bridge

import (
	"context"
	"log/slog"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/internal/turnsummary"
)

const errPrefix = "⚠️ "

func runHubTurns(ctx context.Context, log *slog.Logger, in <-chan contracts.Event, sink gateway.EventSink, engine backend.Backend) {
	runHubTurnsCtl(ctx, in, sink, engine, nil, nil, affordances{log: log, messages: newBridgeMessages(log)}, nil)
}

func runHubTurnsCtl(ctx context.Context, events <-chan contracts.Event, sink gateway.EventSink, engine backend.Backend, orch memory.Orchestrator, ctrl *turnController, aff affordances, pin *scopePin) {
	var lang i18n.Language
	router := turnRouter{sink: sink, backend: engine, orch: orch, ctrl: ctrl, aff: aff, pin: pin}
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-events:
			if !ok {
				return
			}
			switch body := event.Body.(type) {
			case contracts.LanguageEvent:
				lang = languageOf(body.Language)
			case contracts.PickEvent:
				runPick(ctx, sink, engine, body.Choice, event.TurnID)
			default:
				if err := router.route(ctx, event, lang); err != nil {
					logTurnFailure(ctx, aff.log, err)
				}
			}
		}
	}
}

func logTurnFailure(ctx context.Context, log *slog.Logger, err error) {
	if ctx.Err() != nil {
		log.Info("backend turn ended by hub shutdown", "err", err)
		return
	}
	log.Warn("backend turn failed", "err", err)
}

// TurnFailedError reports that the backend ended a turn in error. The gateways
// still receive the reply, which carries the failure; this error is what a caller
// with no gateway, such as a one-shot seed, reports to its operator.
type TurnFailedError struct {
	Err     error
	partial string
}

// Error returns the message of the backend failure that ended the turn.
func (e *TurnFailedError) Error() string { return e.Err.Error() }

// Unwrap returns the backend failure, so errors.Is and errors.AsType reach its cause.
func (e *TurnFailedError) Unwrap() error { return e.Err }

// Notice is the notice the operator reads for the failed turn.
func (e *TurnFailedError) Notice() contracts.Notice { return contracts.NoticeOf(e.Err) }

// PartialOutput is the text the backend streamed in the attempt that failed, since its last reset, empty when it streamed none.
func (e *TurnFailedError) PartialOutput() string { return e.partial }

func settleFailedReply(ctrl *turnController, out string, err error) string {
	if out == "" && !ctrl.wasInterrupted() {
		return errPrefix + err.Error()
	}
	return out
}

func turnOutcome(ctrl *turnController, failure error) contracts.TurnOutcome {
	switch {
	case ctrl.wasInterrupted():
		return contracts.TurnInterrupted
	case failure != nil:
		return contracts.TurnFailed
	}
	return ""
}

func finishTurnReply(ctx context.Context, orch memory.Orchestrator, eng SkillEngine, out string, turn *openedSkills) string {
	if eng != nil {
		names := eng.Detect(out)
		reportSkillUse(ctx, orch, names)
		turn.marked(names)
		out = eng.Strip(out)
	}
	if tr, ok := orch.(memory.TurnReactor); ok {
		out = tr.React(ctx, out)
	}
	return out
}

func runOneTurn(ctx context.Context, sink gateway.EventSink, engine backend.Backend, orch memory.Orchestrator, event contracts.Event, input contracts.InputEvent, ctrl *turnController, eng SkillEngine, aff affordances, pin *scopePin, lang i18n.Language) error {
	mark := turnsummary.Begin(ctx, aff.workdir)
	recallLimit, recallErr := aff.recallBudget()
	if refusal := budgetRefusal(aff.skillErr, recallErr); refusal != nil {
		return refuseBudget(aff.log, sink, event, refusal, aff, lang)
	}
	turnCtx, endTurn := ctrl.begin(ctx)
	defer endTurn()
	turnCtx = aff.approvals.attach(turnCtx, lang)
	if eng != nil {
		eng.Refresh()
	}
	sink = turnEventSink{EventSink: sink, identity: event}
	settledProject := pin.settle(turnCtx, input.Text)
	memCtx, memItems := memoryContext(turnCtx, aff.log, orch, input.Text, recallLimit, lang)
	turn := beginTurnOutbox(aff.log, engine, aff.outbox)
	defer turn.discard()
	composed := composeTurnContext(memCtx, eng, aff, input.Text, lang).withMemoryItems(memItems).withTurn(input.Turn)
	aff.lastTurn.remember(composed.sizes())
	injected, plan := aff.ledger.plan(event.SessionIncarnation, keepsHistory(engine), resumeToken(engine), input.Text, composed)
	prompt := contracts.Prompt{Content: input.Text, Context: injected.String(), Author: input.Who, Attachments: input.Attachments, Language: lang, Outbox: turn.dir}
	var usage contracts.Spend
	var streamed []string
	calls := toolCallGuard{log: aff.log}
	defer calls.report()
	opened := aff.skillOpenings()
	mcpStarted := newStartedMCPCalls()
	onEvent := func(event backend.Event) {
		event = calls.receive(event)
		observeToolCall(opened, event.ToolCall)
		observeMCPCall(mcpStarted, event.ToolCall)
		relayBackendEvent(sink, &usage, event)
		switch event.Kind {
		case backendKindText:
			streamed = append(streamed, event.Detail)
		case backendKindReset:
			streamed = nil
			aff.ledger.reset()
		case backendKindNotice:
			aff.ledger.reset()
		case backendKindUsage:
			if event.InTokens > 0 {
				aff.ledger.observeInput(inputSize(event))
			}
		}
	}
	out, err := engine.Respond(turnCtx, prompt, onEvent)
	if err != nil {
		aff.ledger.reset()
	} else {
		aff.ledger.commit(plan, resumeToken(engine))
	}
	var failure error
	if err != nil {
		out = settleFailedReply(ctrl, out, err)
		if !ctrl.wasInterrupted() {
			failure = &TurnFailedError{Err: err, partial: strings.TrimSpace(strings.Join(streamed, ""))}
		}
	}
	turn.emitFiles(ctx, sink)
	out = withSkillNotice(aff.log, finishTurnReply(ctx, orch, eng, strings.TrimSpace(out), opened), aff.skillErr, lang)
	summary := mark.Finish(ctx, time.Now(), calls.tests.Verdict(err == nil && !ctrl.wasInterrupted()))
	sink.Emit(contracts.Event{Body: contracts.ReplyEvent{Text: out, Outcome: turnOutcome(ctrl, failure), Injected: injected.sizesWithKeys(), Resume: resumeToken(engine), Project: settledProject, Summary: &summary, Spend: usage}})
	recordOpenings(ctx, aff, event, opened)
	recordMCPCalls(ctx, aff, event, mcpStarted)
	observeTurn(ctx, aff.log, orch, &prompt, out)
	return failure
}

func observeTurn(ctx context.Context, log *slog.Logger, orch memory.Orchestrator, prompt *contracts.Prompt, reply string) {
	if orch == nil {
		return
	}
	if err := orch.Observe(ctx, *prompt, reply); err != nil {
		log.Warn("memory observe failed; this turn was not recorded to memory", "err", err)
	}
}

func refuseBudget(log *slog.Logger, sink gateway.EventSink, event contracts.Event, refusal error, aff affordances, lang i18n.Language) error {
	log.Warn("turn refused: a budget cannot be used", "err", refusal)
	turnEventSink{EventSink: sink, identity: event}.Emit(contracts.Event{Body: contracts.ReplyEvent{Text: budgetRefusalText(refusal, aff.messages, lang), Outcome: contracts.TurnFailed}})
	return nil
}

type turnEventSink struct {
	gateway.EventSink

	identity contracts.Event
}

func (s turnEventSink) Emit(event contracts.Event) {
	event.SessionIncarnation = s.identity.SessionIncarnation
	event.TurnID = s.identity.TurnID
	event.Agent = s.identity.Agent
	s.EventSink.Emit(event)
}

func resumeToken(engine backend.Backend) string {
	if ra, ok := resumeAwareOf(engine); ok {
		return ra.ResumeToken()
	}
	return ""
}

func runPick(ctx context.Context, sink gateway.EventSink, engine backend.Backend, value, turnID string) {
	inj, ok := choiceInjectorOf(engine)
	if !ok {
		return
	}
	out, err := inj.InjectChoice(ctx, value)
	if err != nil {
		out = errPrefix + err.Error()
	}
	sink.Emit(contracts.Event{TurnID: turnID, Body: contracts.ReplyEvent{Text: strings.TrimSpace(out)}})
}

func languageOf(tag string) i18n.Language {
	lang, err := i18n.ParseLanguage(tag)
	if err != nil {
		return 0
	}
	return lang
}
