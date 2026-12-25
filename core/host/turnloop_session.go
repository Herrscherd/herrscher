package host

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/modelcatalog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/metrics"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
)

type sessionIdentity struct {
	incarnation string
	agent       string
	terms       func() modelcatalog.Terms
	language    func() i18n.Language
	operator    languageSource
	levels      map[string]string
	salons      map[string]string
}

// RunSession drives a session without a declared identity until ctx is done.
func RunSession(ctx context.Context, sessions *sessionTable, name, channel string, gws []contracts.GatewaySet, acc *control.Acceptor, participants string, m *metrics.Registry, sink sessionSink, gate budgetGate, warnings io.Writer) {
	runSessionIdentified(ctx, sessions, name, channel, gws, acc, participants, m, sink, nil, sessionIdentity{}, nil, gate, warnings)
}

func runSessionIdentified(ctx context.Context, sessions *sessionTable, name, channel string, gws []contracts.GatewaySet, acc *control.Acceptor, participants string, registry *metrics.Registry, sink sessionSink, emit func(contracts.Event), identity sessionIdentity, asked *consent.Broker, gate budgetGate, warnings io.Writer) {
	defer obs.CloseRead(acc)
	approvals := bridgeApprovals{messages: sessions.messages, lang: identity.operator}
	if asked != nil {
		approvals.asker = asked.Asker(name, consent.BridgeBound)
	}
	if approvals.lang == nil {
		approvals.lang = fixedLanguageSource(i18n.English)
	}
	toBridge := make(chan contracts.Event)
	fromBridge := make(chan contracts.Event)
	driver := newSessionDriver(sessions.messages, name, gws, toBridge, fromBridge, warnings)
	driver.renewLease = sessions.renewLease
	driver.sessions = sessions
	driver.persists = sessions.persists
	driver.recalls = sessions.recalls
	driver.incarnation = identity.incarnation
	driver.agent = identity.agent
	driver.audience = audience.New(channel, audience.Following{Gateways: gws, Levels: identity.levels, Salons: identity.salons})
	driver.outboxRoot = sessions.outboxRoot
	driver.outboundMaxBytes = sessions.outboundMaxBytes
	driver.telemetry = sessions.telemetry
	driver.fileSenders = sessions.fileSenders
	driver.participants = participants
	driver.metrics = registry
	driver.sink = sink
	driver.emitTap = emit
	driver.terms = identity.terms
	driver.language = identity.language
	driver.operator = identity.operator
	driver.deliverThrough(sessions.quiet)
	sessions.attachCompaction(driver, name)
	if gate != nil {
		driver.gate = gate
	}
	driver.keepsAccess = sessionKeepsAccess(sessions.store, name)
	driver.signIns = sessions.signIns
	driver.signInStore = sessions.store
	driver.cursorStore = sessions.store
	driver.signInKeeper = sessions.keeper
	driver.notice = operatorSignInNotice{table: sessions, ledger: sessions.ledger}
	driver.signInWait = mcpregistry.SignInWait
	if sessions.store != nil {
		driver.parked = parkedturns.New(name, sessions.store)
	}
	driver.onDayCapParked = sessions.wakeDayRelief
	sessions.register(name, driver)
	driver.resumeParked()
	driverCtx, stopDriver := context.WithCancel(ctx)
	driverDone := make(chan struct{})
	go func() {
		defer close(driverDone)
		driver.run(driverCtx)
	}()
	defer sessions.retire(name, driver, stopDriver, driverDone)

	for {
		select {
		case <-ctx.Done():
			return
		case conn, ok := <-acc.Conns():
			if !ok {
				return
			}
			serveConn(ctx, conn, toBridge, fromBridge, driver.link.HangUp, approvals)
		}
	}
}

func serveConn(ctx context.Context, conn *control.Conn, toBridge <-chan contracts.Event, fromBridge chan<- contracts.Event, hangUp func(), approvals bridgeApprovals) {
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer obs.CloseRead(conn)
	defer hangUp()

	go func() {
		obs.LogCleanup(conn.Scan(func(event contracts.Event) error {
			return relayFromBridge(cctx, conn, approvals, fromBridge, event)
		}))
		cancel()
	}()

	for {
		select {
		case <-cctx.Done():
			return
		case event := <-toBridge:
			if cctx.Err() != nil {
				return
			}
			if err := conn.Write(event); err != nil {
				return
			}
		}
	}
}

type bridgeApprovals struct {
	asker    contracts.ApprovalAsker
	messages *clitext.Messages
	lang     languageSource
}

func (a bridgeApprovals) refusal(requestID string, cause error, key clitext.Key) contracts.ApprovalAnswer {
	return contracts.ApprovalAnswer{ID: requestID, Decision: contracts.DecisionDeny, Reason: a.messages.CausedText(a.lang(), cause, key, nil)}
}

func relayFromBridge(ctx context.Context, conn *control.Conn, approvals bridgeApprovals, fromBridge chan<- contracts.Event, event contracts.Event) error {
	if event.T == eventwire.EventApprovalAsk {
		go answerBridgeApproval(ctx, conn, approvals, event.Value)
		return nil
	}
	select {
	case fromBridge <- event:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func answerBridgeApproval(ctx context.Context, conn *control.Conn, approvals bridgeApprovals, value string) {
	var req contracts.ApprovalRequest
	if err := json.Unmarshal([]byte(value), &req); err != nil {
		slog.Warn("approval request from the bridge is unreadable", "err", err)
		var envelope struct {
			ID string `json:"ID"`
		}
		if json.Unmarshal([]byte(value), &envelope) == nil && envelope.ID != "" {
			writeBridgeAnswer(conn, approvals.refusal(envelope.ID, err, clitext.ApprovalRequestUnreadable))
		}
		return
	}
	if req.Protocol != protocol.Version {
		slog.Warn("approval request from the bridge is refused", "protocol", req.Protocol, "want", protocol.Version)
		writeBridgeAnswer(conn, contracts.ApprovalAnswer{ID: req.ID, Decision: contracts.DecisionDeny, Refusal: contracts.RefusalInvalid})
		return
	}
	if approvals.asker == nil {
		writeBridgeAnswer(conn, approvals.refusal(req.ID, nil, clitext.ApprovalNoDesk))
		return
	}
	writeBridgeAnswer(conn, approvals.asker(ctx, req))
}

func writeBridgeAnswer(conn *control.Conn, answer contracts.ApprovalAnswer) {
	answer.Protocol = protocol.Version
	payload, err := json.Marshal(answer)
	if err != nil {
		slog.Warn("approval answer cannot be encoded", "err", err)
		return
	}
	if err := conn.Write(contracts.Event{T: eventwire.ApprovalAnswerMessage, Value: string(payload)}); err != nil {
		slog.Debug("approval answer not delivered", "err", err)
	}
}
