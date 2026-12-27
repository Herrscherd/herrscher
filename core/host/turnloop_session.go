package host

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
)

func (t *sessionTable) equip(needs driverNeeds) driverNeeds {
	needs.messages = t.messages
	needs.log = obs.Stderr(false)
	needs.quiet = t.quiet
	needs.files = outfiles.NewBox(outfiles.Needs{Root: t.outboxRoot, MaxBytes: t.outboundMaxBytes, Log: slog.Default()})
	needs.fileSenders = t.fileSenders
	needs.keepsAccess = connectionview.KeepsAccess(t.store, needs.name)
	needs.signInDesk = t.signIns()
	needs.policy, needs.percent = t.compactionOf(needs.name)
	needs.persists = t.persists
	needs.recalls = t.recalls
	needs.telemetry = t.telemetry
	needs.relay = t.relayFrom(needs.name)
	needs.mentions = t.mentionsOf(needs.name)
	needs.renewLease = func() { t.renewLease(needs.name) }
	needs.onDayCapParked = t.wakeDayRelief
	if t.store != nil {
		needs.cursors, needs.kept = t.store, t.store
	}
	return needs
}

func runSession(ctx context.Context, sessions *sessionTable, acc *control.Acceptor, asked *consent.Broker, needs driverNeeds) {
	defer obs.CloseRead(acc)
	name := needs.name
	approvals := bridgeApprovals{messages: sessions.messages, lang: needs.operator}
	if asked != nil {
		approvals.asker = asked.Asker(name, consent.BridgeBound)
	}
	if approvals.lang == nil {
		approvals.lang = fixedLanguageSource(i18n.English)
	}
	toBridge := make(chan contracts.Event)
	fromBridge := make(chan contracts.Event)
	needs.link = bridgelink.New(toBridge, fromBridge)
	driver := newDriver(sessions.equip(needs))
	sessions.register(driver)
	driver.Backlog.Resume()
	driverCtx, stopDriver := context.WithCancel(ctx)
	driverDone := make(chan struct{})
	go func() {
		defer close(driverDone)
		driver.Run(driverCtx)
	}()
	defer sessions.retire(driver, stopDriver, driverDone)

	for {
		select {
		case <-ctx.Done():
			return
		case conn, ok := <-acc.Conns():
			if !ok {
				return
			}
			serveConn(ctx, conn, toBridge, fromBridge, needs.link.HangUp, approvals)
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
