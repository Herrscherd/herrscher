package host

import (
	"context"
	"io"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/daemonsocket"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/presence"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

type sessionRoom struct {
	acceptor *control.Acceptor
	commands io.Closer
	serving  daemonsocket.Serving
	serve    func(ctx context.Context)
}

func (r sessionRoom) Run(ctx context.Context) error {
	r.serve(ctx)
	return r.acceptor.Err()
}

func (r sessionRoom) Close() {
	obs.LogCleanup(r.acceptor.Close())
	obs.LogCleanup(r.commands.Close())
	<-r.serving.Stopped
}

func (r sessionRoom) Released() <-chan struct{} {
	return r.serving.Released
}

func (h *hub) openSession(ctx context.Context, sess state.Session) (presence.Room, error) {
	if h.runtime.Dir() == "" {
		return nil, errNoRuntimeLayout
	}
	controlPath := control.SocketPath(h.runtime, h.instanceID, sess.Name)
	if err := h.runtime.Check(controlPath); err != nil {
		return nil, err
	}
	listener, err := h.listen(context.WithoutCancel(ctx), controlPath)
	if err != nil {
		return nil, h.notOpened(sess.Name, err)
	}
	acceptor := control.Serve(context.WithoutCancel(ctx), listener)
	h.noteListened(sess.Name)
	commands, err := daemonsocket.Listen(ctx, h.runtime, daemonlink.SessionCommandPath(h.runtime, h.instanceID, sess.Name))
	if err != nil {
		obs.LogCleanup(acceptor.Close())
		return nil, h.notOpened(sess.Name, err)
	}
	needs := h.driverNeedsOf(sess)
	h.trail.Announce(sess.Name, sessionstore.MarksOf(sess))
	server := h.sessionServer(sess.Name)
	return sessionRoom{
		acceptor: acceptor,
		commands: commands,
		serving:  server.Serve(ctx, commands),
		serve:    func(ctx context.Context) { runSession(ctx, h.sessions, acceptor, h.asked, needs) },
	}, nil
}

func (h *hub) notOpened(name string, cause error) error {
	return h.messages.CausedFailure(i18n.English, cause, clitext.SessionGoLive, clitext.Params{clitext.ParamName: name})
}

func (h *hub) driverNeedsOf(sess state.Session) driverNeeds {
	return driverNeeds{
		name:        sess.Name,
		incarnation: sess.Incarnation,
		agent:       sess.Agent,
		channel:     sess.ChannelID,
		following:   audience.Following{Gateways: boundGateways(h.gws, sess.BoundGateways()), Levels: sess.NotifyLevels, Salons: sess.Salons},
		warnings:    h.warnings,
		language:    liveSessionLanguage(h.st, sess.Name),
		operator:    h.languages.operator,
		publish:     h.shells.tap(sess.Incarnation, eventTap(h.sessions.notices.Publish, sess.Name)),
		gate:        h.budgetGate(),
		terms:       liveModelTerms(h.st, h.models, sess.Name),
		sink:        h.liveSink(sess),
		metrics:     h.metrics,
		mentions:    h.mentions.of(sess.Name),
	}
}

func (h *hub) noteListened(session string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.listenedSessions[session] = struct{}{}
}
