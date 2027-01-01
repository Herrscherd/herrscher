package host

import (
	"context"
	"io"
	"maps"
	"net"
	"slices"
	"sync"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/daemonsocket"
	"github.com/Herrscherd/herrscher/core/internal/metrics"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/mention"
	"github.com/Herrscherd/herrscher/core/internal/session/presence"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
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

type sessionRooms struct {
	hostVoice

	store    *state.State
	sessions *sessionTable
	records  *turnRecords
	routes   mention.Resolver
	permit   botPermit
	serve    func(session string) daemonsocket.Server

	runtime    runtimedir.Layout
	instanceID string
	listen     func(ctx context.Context, path string) (net.Listener, error)

	gateways []Deps
	models   *modelcatalog.Discovery
	asked    *consent.Broker
	budget   *budget.Budget
	metrics  *metrics.Registry
	mentions mentionReader
	shells   *shellWatch

	mu               sync.Mutex
	listenedSessions map[string]struct{}
}

func newSessionRooms(voice hostVoice, needs hubNeeds, records *turnRecords, routes mention.Resolver, permit botPermit, serve func(session string) daemonsocket.Server) *sessionRooms {
	return &sessionRooms{
		hostVoice:        voice,
		store:            needs.store,
		sessions:         needs.sessions,
		records:          records,
		routes:           routes,
		permit:           permit,
		serve:            serve,
		runtime:          needs.runtime,
		instanceID:       needs.instanceID,
		listen:           needs.listen,
		gateways:         needs.gateways,
		models:           needs.models,
		asked:            needs.asked,
		budget:           needs.budget,
		metrics:          needs.metrics,
		mentions:         needs.mentions,
		shells:           needs.shells,
		listenedSessions: make(map[string]struct{}),
	}
}

func (o *sessionRooms) open(ctx context.Context, sess state.Session) (presence.Room, error) {
	if o.runtime.Dir() == "" {
		return nil, errNoRuntimeLayout
	}
	controlPath := control.SocketPath(o.runtime, o.instanceID, sess.Name)
	if err := o.runtime.Check(controlPath); err != nil {
		return nil, err
	}
	listener, err := o.listen(context.WithoutCancel(ctx), controlPath)
	if err != nil {
		return nil, o.notOpened(sess.Name, err)
	}
	acceptor := control.Serve(context.WithoutCancel(ctx), listener)
	o.noteListened(sess.Name)
	commands, err := daemonsocket.Listen(ctx, o.runtime, daemonlink.SessionCommandPath(o.runtime, o.instanceID, sess.Name))
	if err != nil {
		obs.LogCleanup(acceptor.Close())
		return nil, o.notOpened(sess.Name, err)
	}
	needs := o.driverNeedsOf(sess)
	o.records.trail.Announce(sess.Name, sessionstore.MarksOf(sess))
	server := o.serve(sess.Name)
	return sessionRoom{
		acceptor: acceptor,
		commands: commands,
		serving:  server.Serve(ctx, commands),
		serve:    func(ctx context.Context) { runSession(ctx, o.sessions, acceptor, o.asked, needs) },
	}, nil
}

func (o *sessionRooms) notOpened(name string, cause error) error {
	return o.messages.CausedFailure(i18n.English, cause, clitext.SessionGoLive, clitext.Params{clitext.ParamName: name})
}

func (o *sessionRooms) driverNeedsOf(sess state.Session) driverNeeds {
	return driverNeeds{
		name:        sess.Name,
		incarnation: sess.Incarnation,
		agent:       sess.Agent,
		channel:     sess.ChannelID,
		following:   audience.Following{Gateways: boundGateways(o.gateways, sess.BoundGateways()), Levels: sess.NotifyLevels, Salons: sess.Salons, Enabled: o.store.GatewayEnabled},
		warnings:    o.warnings,
		language:    liveSessionLanguage(o.store, sess.Name),
		operator:    o.languages.operator,
		publish:     o.shells.tap(sess.Incarnation, eventTap(o.sessions.notices.Publish, sess.Name)),
		gate:        budgetGateOf(o.budget),
		terms:       liveModelTerms(o.store, o.models, sess.Name),
		sink:        o.records.liveSink(sess),
		metrics:     o.metrics,
		mentions:    o.mentions.of(sess.Name),
		relay:       o.sessions.relayFrom(sess.Name, o.routes, o.permit),
	}
}

func (o *sessionRooms) noteListened(session string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.listenedSessions[session] = struct{}{}
}

func (o *sessionRooms) socketPaths() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	paths := []string{daemonlink.CommandPath(o.runtime, o.instanceID), daemonlink.EventsPath(o.runtime, o.instanceID)}
	for _, session := range slices.Collect(maps.Keys(o.listenedSessions)) {
		paths = append(paths, daemonlink.SessionCommandPath(o.runtime, o.instanceID, session), control.SocketPath(o.runtime, o.instanceID, session))
	}
	return paths
}
