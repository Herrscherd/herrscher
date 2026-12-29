package bridge

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
)

const waitParam = "Wait"

const refusedInvalidKey = "approval.refused_invalid"

var errAnswerInvalid = errors.New("approval answer was refused as invalid")

type approvalReply struct {
	answer contracts.ApprovalAnswer
	err    error
}

type approvalChannel struct {
	send     func(contracts.Event) error
	log      *slog.Logger
	messages *bridgeMessages
	wait     time.Duration
	mu       sync.Mutex
	waiting  map[string]chan approvalReply
}

func newApprovalChannel(log *slog.Logger, send func(contracts.Event) error, wait time.Duration) *approvalChannel {
	return &approvalChannel{send: send, log: log, messages: newBridgeMessages(log), wait: wait, waiting: make(map[string]chan approvalReply)}
}

func (c *approvalChannel) attach(ctx context.Context, lang i18n.Language) context.Context {
	if c == nil {
		return ctx
	}
	return contracts.WithApprovalAsker(ctx, c.asker(lang))
}

func (c *approvalChannel) asker(lang i18n.Language) contracts.ApprovalAsker {
	return func(ctx context.Context, req contracts.ApprovalRequest) contracts.ApprovalAnswer {
		return c.ask(ctx, lang, req)
	}
}

func (c *approvalChannel) ask(ctx context.Context, lang i18n.Language, req contracts.ApprovalRequest) contracts.ApprovalAnswer {
	req.Protocol = protocol.Version
	answers, registered := c.register(req.ID)
	if !registered {
		return c.refusal(lang, req, c.messages.render(lang, "approval.duplicate", nil))
	}
	defer c.unregister(req.ID)
	timer := time.NewTimer(c.wait)
	defer timer.Stop()
	if err := c.send(contracts.Event{Body: contracts.ApprovalAskEvent{Request: req}}); err != nil {
		return c.refusal(lang, req, err.Error())
	}
	select {
	case reply := <-answers:
		if errors.Is(reply.err, errAnswerInvalid) {
			return c.refusal(lang, req, c.messages.render(lang, refusedInvalidKey, nil))
		}
		return reply.answer
	case <-ctx.Done():
		return c.refusal(lang, req, ctx.Err().Error())
	case <-timer.C:
		return c.refusal(lang, req, c.messages.render(lang, "approval.no_answer", map[string]any{waitParam: c.wait.String()}))
	}
}

func (c *approvalChannel) register(requestID string) (chan approvalReply, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, taken := c.waiting[requestID]; taken {
		return nil, false
	}
	answers := make(chan approvalReply, 1)
	c.waiting[requestID] = answers
	return answers, true
}

func (c *approvalChannel) unregister(requestID string) {
	c.mu.Lock()
	delete(c.waiting, requestID)
	c.mu.Unlock()
}

func (c *approvalChannel) deliver(event contracts.Event) bool {
	body, isAnswer := event.Body.(contracts.ApprovalAnswerEvent)
	if !isAnswer {
		return false
	}
	reply := readAnswerReply(body.Answer)
	c.mu.Lock()
	answers, ok := c.waiting[body.Answer.ID]
	delete(c.waiting, body.Answer.ID)
	c.mu.Unlock()
	if ok {
		answers <- reply
	}
	return true
}

func readAnswerReply(answer contracts.ApprovalAnswer) approvalReply {
	if answer.Protocol != protocol.Version || answer.Refusal == contracts.RefusalInvalid {
		return approvalReply{err: errAnswerInvalid}
	}
	return approvalReply{answer: answer}
}

func (c *approvalChannel) refusal(lang i18n.Language, req contracts.ApprovalRequest, cause string) contracts.ApprovalAnswer {
	return contracts.ApprovalAnswer{
		ID:       req.ID,
		Decision: contracts.DecisionDeny,
		Reason:   c.messages.renderCaused(lang, "approval.unavailable", nil, cause),
	}
}
