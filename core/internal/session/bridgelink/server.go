package bridgelink

import (
	"context"
	"encoding/json"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

// Approvals answers what the bridge asks before its agent runs a tool. Ask already knows the session it
// speaks for, so a request never chooses it. Without Ask, every request is refused.
type Approvals struct {
	Ask      contracts.ApprovalAsker
	Messages *clitext.Messages
	Language func() i18n.Language
}

// Server is the daemon's end of the bridge of one session: it carries the link over the connections the
// bridge opens, and answers the approvals it asks.
type Server struct {
	link      *Link
	outgoing  chan contracts.Event
	incoming  chan contracts.Event
	approvals Approvals
}

// NewServer returns the daemon's end of a bridge that has not connected yet.
func NewServer(approvals Approvals) *Server {
	outgoing, incoming := make(chan contracts.Event), make(chan contracts.Event)
	return &Server{link: New(outgoing, incoming), outgoing: outgoing, incoming: incoming, approvals: approvals}
}

// Link returns the session's end of the traffic.
func (s *Server) Link() *Link {
	return s.link
}

// Serve carries the link over each connection in turn, until ctx ends or no connection can come any more.
func (s *Server) Serve(ctx context.Context, connections <-chan *control.Conn) {
	for {
		select {
		case <-ctx.Done():
			return
		case conn, open := <-connections:
			if !open {
				return
			}
			s.carry(ctx, conn)
		}
	}
}

func (s *Server) carry(ctx context.Context, conn *control.Conn) {
	connected, disconnect := context.WithCancel(ctx)
	defer disconnect()
	defer obs.CloseRead(conn)
	defer s.link.HangUp()

	go func() {
		obs.LogCleanup(conn.ScanReporting(func(event contracts.Event) error {
			return s.receive(connected, conn, event)
		}, func(line []byte) {
			refuseUnreadableAsk(conn, line)
		}))
		disconnect()
	}()

	for {
		select {
		case <-connected.Done():
			return
		case event := <-s.outgoing:
			if connected.Err() != nil {
				return
			}
			if err := conn.Write(event); err != nil {
				return
			}
		}
	}
}

func (s *Server) receive(ctx context.Context, conn *control.Conn, event contracts.Event) error {
	if ask, isAsk := event.Body.(contracts.ApprovalAskEvent); isAsk {
		go s.approvals.answer(ctx, conn, ask.Request)
		return nil
	}
	select {
	case s.incoming <- event:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a Approvals) answer(ctx context.Context, conn *control.Conn, request contracts.ApprovalRequest) {
	if request.Protocol != protocol.Version {
		slog.Warn("approval request from the bridge is refused", "protocol", request.Protocol, "want", protocol.Version)
		reply(conn, contracts.ApprovalAnswer{ID: request.ID, Decision: contracts.DecisionDeny, Refusal: contracts.RefusalInvalid})
		return
	}
	if a.Ask == nil {
		reply(conn, a.refusal(request.ID, nil, clitext.ApprovalNoDesk))
		return
	}
	reply(conn, a.Ask(ctx, request))
}

func (a Approvals) refusal(requestID string, cause error, key clitext.Key) contracts.ApprovalAnswer {
	return contracts.ApprovalAnswer{ID: requestID, Decision: contracts.DecisionDeny, Reason: a.Messages.CausedText(a.Language(), cause, key, nil)}
}

func refuseUnreadableAsk(conn *control.Conn, line []byte) {
	if id := unreadableAskID(line); id != "" {
		reply(conn, contracts.ApprovalAnswer{ID: id, Decision: contracts.DecisionDeny, Refusal: contracts.RefusalInvalid})
	}
}

func unreadableAskID(line []byte) string {
	var event struct {
		Type  contracts.EventType `json:"t"`
		Value string              `json:"value"`
	}
	if json.Unmarshal(line, &event) != nil || event.Type != contracts.EventApprovalAsk {
		return ""
	}
	var request struct {
		ID string `json:"ID"`
	}
	if json.Unmarshal([]byte(event.Value), &request) != nil {
		return ""
	}
	return request.ID
}

func reply(conn *control.Conn, answer contracts.ApprovalAnswer) {
	answer.Protocol = protocol.Version
	if err := conn.Write(contracts.Event{Body: contracts.ApprovalAnswerEvent{Answer: answer}}); err != nil {
		slog.Warn("approval answer not delivered", "err", err)
	}
}
