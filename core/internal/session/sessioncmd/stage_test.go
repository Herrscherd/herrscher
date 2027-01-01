package sessioncmd

import (
	"context"
	"log/slog"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/provisionview"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/state/workplaceview"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/foldertest"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/launchtest"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

type stagedAgents interface {
	Get(name string) (agent.Agent, bool)
	Default() (string, error)
	Soul(name string) (string, error)
}

type stagedClaims struct {
	turn  func(session string) (func(), bool)
	start func(session string) (func(), bool)
}

func (c stagedClaims) Turn(session string) (func(), bool) { return c.turn(session) }

func (c stagedClaims) Start(session string) (func(), bool) { return c.start(session) }

type unwatchedWrites struct{}

func (unwatchedWrites) Begin() func() { return func() {} }

type unheardNotices struct{}

func (unheardNotices) Notify(context.Context, string, home.Ref, []string, string, i18n.Language, contracts.Notice) {
}

type stage struct {
	st               *state.State
	homes            *home.Desk
	sup              sessionstore.Supervisor
	agents           stagedAgents
	hs               *hostsByName
	places           *workplace.Desk
	folders          *provision.Desk
	messages         *clitext.Messages
	launch           *launch.Chooser
	approvals        approval.Gates
	partDir          string
	folds            *transcripts.Cache
	language         func() i18n.Language
	clock            func() time.Time
	claims           stagedClaims
	seed             func(session, message string) bool
	notices          lifecycle.Notices
	projectChanged   func(session, project string, notice contracts.Notice)
	retirement       func(ctx context.Context, session string) func(ctx context.Context) string
	retireProjection func(ctx context.Context, session string) ([]string, error)
}

func (h *stage) needs() LifecycleNeeds {
	records := sessionstore.Records{Store: h.st, Writes: unwatchedWrites{}}
	files := sessionstore.Files{Records: records, Folder: h.partDir, Folds: h.folds, Now: h.clock, Log: quietLog()}
	owned := sessionstore.Projects{
		Records: records,
		Hosts:   h.hs,
		Explain: func(err error) error { return projects.Explain(h.messages, h.language(), err) },
	}
	desk := lifecycle.New(lifecycle.Needs{
		Sessions:         records,
		Register:         sessionstore.Register{Files: files},
		Pauses:           records,
		Settings:         records,
		Memberships:      owned,
		Traces:           sessionstore.Traces{Files: files},
		Claims:           h.claims,
		Courier:          lifecycle.Courier{Seed: h.seed, Refuse: func(string, string) {}, After: alreadyWaited},
		PlanRetirement:   h.retirement,
		RetireProjection: h.retireProjection,
		ProjectChanged:   h.projectChanged,
		Agents:           sessionstore.Agents{Profiles: h.agents},
		Projects:         owned,
		Rooms:            sessionstore.Rooms{Records: records, Hosts: h.hs},
		Processes:        sessionstore.Processes{Store: h.st, Supervisor: h.sup},
		Approvals:        h.approvals,
		Folders:          sessionstore.Folders{Desk: h.folders},
		Notices:          h.notices,
		Homes:            h.homes,
		Places:           h.places,
		Launches:         h.launch,
		DefaultGateways:  func() []string { return []string{"chat"} },
		Language:         h.language,
		Now:              h.clock,
		Log:              quietLog(),
	})
	return LifecycleNeeds{Messages: h.messages, Language: h.language, Desk: desk, WriteLimit: provision.OperationTimeout}
}

func alreadyWaited(time.Duration) <-chan time.Time {
	waited := make(chan time.Time)
	close(waited)
	return waited
}

func quietLog() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func neverBusy(string) (func(), bool) {
	return func() {}, true
}

func stageOver(t *testing.T, homes *home.Desk, sup sessionstore.Supervisor, wt workplaceview.Worktrees, st *state.State) *stage {
	t.Helper()
	h := &stage{
		st:             st,
		homes:          homes,
		sup:            sup,
		agents:         agent.NewStore(t.TempDir()),
		hs:             &hostsByName{remoteHosts: unknownHosts{}, st: st, local: wt},
		messages:       clitext.NewMessages(),
		approvals:      noCallGated("agent exposes no permission hook"),
		partDir:        t.TempDir(),
		folds:          transcripts.NewCache(quietLog()),
		language:       speaking(i18n.English),
		clock:          time.Now,
		claims:         stagedClaims{turn: neverBusy, start: neverBusy},
		seed:           func(string, string) bool { return false },
		notices:        unheardNotices{},
		projectChanged: func(string, string, contracts.Notice) {},
		retirement: func(context.Context, string) func(context.Context) string {
			return func(context.Context) string { return "" }
		},
		retireProjection: func(context.Context, string) ([]string, error) { return nil, nil },
	}
	h.folders = foldersOf(t, h)
	h.places = placesOver(h, h.hs, &fakeForge{})
	launchWorld(h)
	return h
}

func newStage(t *testing.T, channelKind string) (*stage, *fakeChannelAdmin, *fakeSup, *fakeWT, *fakeForge, *state.State) {
	t.Helper()
	d := &fakeChannelAdmin{channelKind: channelKind}
	sup := &fakeSup{}
	wt := &fakeWT{path: t.TempDir(), scratchBase: t.TempDir()}
	fg := &fakeForge{}
	st := state.NewState(t.TempDir() + "/s.json")
	st.ApplyDefaults(nil, "", "")
	st.InstanceID = testInstance
	h := stageOver(t, homesOf(home.Needs{Home: d}), sup, wt, st)
	h.places = placesOver(h, h.hs, fg)
	return h, d, sup, wt, fg, st
}

func placesOver(h *stage, hosts workplaceview.Hosts, forge workplace.Forge) *workplace.Desk {
	return workplace.New(workplace.Needs{
		Machines: workplaceview.Machines{Hosts: hosts},
		Projects: workplaceview.Projects{Store: h.st, Log: quietLog()},
		Sessions: workplaceview.Sessions{Store: h.st},
		Forge:    forge,
		Log:      quietLog(),
	})
}

type currentParts struct{ stage *stage }

func (p currentParts) Get(name string) (agent.Agent, bool) { return p.stage.agents.Get(name) }

func (p currentParts) Vendor(ctx context.Context, runtime launch.Runtime) (string, error) {
	return p.stage.launch.Vendor(ctx, runtime)
}

func (p currentParts) gated(vendor string) bool { return p.stage.approvals.Gated(vendor) }

func foldersOf(t *testing.T, h *stage) *provision.Desk {
	t.Helper()
	current := currentParts{h}
	return provision.New(provision.Needs{
		Agents:   current,
		Sessions: provisionview.Sessions{Store: h.st, Vendors: current, Gated: current.gated},
		Hosts:    h.hs,
		Source:   foldertest.Source(t, h.st),
		Messages: h.messages,
		Language: h.language,
		Log:      quietLog(),
	})
}

type storedAgents struct{ stage *stage }

func (a storedAgents) InUse() string {
	return agent.DefaultInUse(a.stage.agents, quietLog())
}

func (a storedAgents) Profile(name string) (launch.Profile, bool) {
	found, known := a.stage.agents.Get(name)
	if !known {
		return launch.Profile{}, false
	}
	return launch.Profile{
		Vendor:         found.Backend,
		Model:          found.Model,
		Account:        found.Account,
		FallbackModel:  found.FallbackModel,
		FallbackVendor: found.FallbackVendor,
		KeepsAccount:   found.AccountFallback == agent.SwitchOff,
	}, true
}

func launchWorld(h *stage) *launchtest.World {
	world := &launchtest.World{}
	needs := world.Needs("banyan")
	needs.Agents = storedAgents{h}
	h.launch = launch.New(needs)
	return world
}
