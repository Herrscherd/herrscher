package host

import (
	"cmp"
	"context"
	"io"
	"log/slog"
	"net"
	"time"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/botdoor"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/devices/audit"
	"github.com/Herrscherd/herrscher/core/internal/metrics"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/presence"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionview"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type hubNeeds struct {
	store     *state.State
	reg       *cli.Registry
	sessions  *sessionTable
	approvals *approvaldesk.Desk
	infos     *sessionview.Infos
	cohorts   *coordination.Cohorts
	forges    *hosted.Families

	warnings  io.Writer
	languages spokenLanguages
	log       *slog.Logger

	gateways     []Deps
	writes       config.PluginWrites
	connectors   *connectorcmd.Mounted
	accessAsked  func(questionID string) bool
	asked        *consent.Broker
	selfRestarts *admission.Restarts
	budget       *budget.Budget

	voices *agent.Directory
	agents *agent.Store

	partDir     string
	seedBackend func(context.Context, state.Session) (backend.Backend, error)
	models      *modelcatalog.Discovery

	metrics     *metrics.Registry
	deviceSpans commandExporter
	now         func() time.Time

	instanceID  string
	runtime     runtimedir.Layout
	listen      func(ctx context.Context, path string) (net.Listener, error)
	shells      *shellWatch
	mentions    mentionReader
	turnPushes  *sessiongit.TurnPushes
	turnReviews *sessionforge.TurnReviews

	bridges       presence.Bridges
	machines      sessionstore.Machines
	claim         func(lifecycle.Session) (func(), error)
	foresee       func(context.Context, launch.Wish) (launch.Runtime, error)
	stopped       <-chan struct{}
	teardownGrace time.Duration
	warnBudget    time.Duration
}

func (n hubNeeds) withDefaults() hubNeeds {
	n.languages.store = n.store
	if n.cohorts == nil {
		n.cohorts = coordination.NewCohorts()
	}
	if n.log == nil {
		n.log = slog.Default()
	}
	if n.accessAsked == nil {
		n.accessAsked = func(string) bool { return false }
	}
	if n.now == nil {
		n.now = time.Now
	}
	if n.listen == nil {
		n.listen = control.Listen
	}
	if n.shells == nil {
		n.shells = newShellWatch(n.store)
	}
	if n.turnPushes == nil {
		n.turnPushes = sessiongit.NewTurnPushes(sessionCheckouts{store: n.store}, sessionRemoteLimit, n.log)
	}
	if n.turnReviews == nil {
		n.turnReviews = sessionforge.NewTurnReviews(nil, n.log)
	}
	if n.claim == nil {
		n.claim = noResumeClaim
	}
	if n.foresee == nil {
		n.foresee = runtimeAsWished
	}
	n.teardownGrace = cmp.Or(n.teardownGrace, defaultTeardownGrace)
	n.warnBudget = cmp.Or(n.warnBudget, warnsink.WriteBudget)
	return n
}

func noResumeClaim(lifecycle.Session) (func(), error) {
	return func() {}, nil
}

func runtimeAsWished(_ context.Context, wish launch.Wish) (launch.Runtime, error) {
	return launch.Runtime{Agent: wish.Agent, Vendor: wish.Vendor}, nil
}

type hub struct {
	hostVoice

	st            *state.State
	reg           *cli.Registry
	sessions      *sessionTable
	infos         *sessionview.Infos
	approvals     *approvaldesk.Desk
	forges        *hosted.Families
	voices        *agent.Directory
	sink          *warnsink.Sink
	presence      *presence.Keeper
	teardownGrace time.Duration

	door     *frontDoor
	mentions *mentionDesk
	bots     *botdoor.Door
	records  *turnRecords
	rooms    *sessionRooms
	seeds    *seedRuntimes
	devices  *audit.Journal
}

func newHub(needs hubNeeds) *hub {
	needs = needs.withDefaults()
	voice := hostVoice{messages: needs.sessions.messages, languages: needs.languages, warnings: needs.warnings}
	sink := warnsink.New(needs.warnings, warnsink.Lines{Lost: voice.lostWarningLine, StillRunning: voice.writeStillRunningLine}, needs.log, needs.warnBudget)
	voice.warnings = sink
	door := newFrontDoor(voice, needs)
	records := newTurnRecords(voice, needs)
	created := &hub{
		hostVoice:     voice,
		st:            needs.store,
		reg:           needs.reg,
		sessions:      needs.sessions,
		infos:         needs.infos,
		approvals:     needs.approvals,
		forges:        needs.forges,
		voices:        needs.voices,
		sink:          sink,
		teardownGrace: needs.teardownGrace,
		door:          door,
		mentions:      &mentionDesk{hostVoice: voice, store: needs.store, reg: needs.reg, door: door},
		bots:          newBotDoor(door, needs),
		records:       records,
		seeds:         &seedRuntimes{hostVoice: voice, records: records, backend: needs.seedBackend, models: needs.models, asked: needs.asked, sessions: needs.sessions},
		devices:       newDeviceJournal(needs),
	}
	created.rooms = newSessionRooms(voice, needs, records, created.mentions.route, created.bots.Permits, created.sessionServer)
	created.presence = newPresence(voice, needs, sink, records.turnPushes, created.rooms.open)
	if needs.store != nil {
		needs.store.OnSessionRenamed(created.presence.Renamed)
	}
	return created
}
