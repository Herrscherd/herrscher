package supervisor

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/metrics"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

// Needs is what a supervisor is given at creation. Bin and Layout are required.
// A nil SSHVersion reads the ssh banner on each use, and a nil Log writes to the
// standard error. Every nil function leaves out what it would have given the bridge.
//
// CommandSocket is per session, because the listener a connection arrives on tells the
// daemon who is calling: a session pointed at the operator's socket would hold the
// operator's authority. BridgeEnv is read at each launch and holds the KEY=VALUE
// entries every bridge gets over the inherited environment; RemoteEnv names those a
// bridge on another host receives. Ungated says why the tool calls of a provider go
// ungated, and nil when they are gated.
type Needs struct {
	Bin           string
	Layout        runtimedir.Layout
	SSHVersion    *runner.SSHVersion
	Log           *slog.Logger
	Metrics       *metrics.Registry
	AgentsRoot    string
	StatePath     string
	InstanceID    string
	Hosts         func(name string) (Placement, bool)
	Ungated       func(vendor string) error
	CommandSocket func(session string) string
	SessionToken  func(session string) string
	BridgeEnv     func(session string) []string
	RemoteEnv     []string
	LocalPrepare  func(ctx context.Context, sess Session)
	Failed        func(sess Session, stage Stage, err error)
}

// New builds a Supervisor bound to ctx.
func New(ctx context.Context, needs Needs) *Supervisor {
	log := needs.Log
	if log == nil {
		log = obs.NewLogger(os.Stderr, slog.LevelInfo)
	}
	sup := &Supervisor{
		ctx:          ctx,
		needs:        needs,
		log:          log.With("component", "supervisor"),
		runs:         make(map[string]*supervisedRun),
		sleep:        time.After,
		now:          time.Now,
		verifyBinary: runner.VerifyBinaryOver,
		memory:       defaultMemoryWatch(),
	}
	sup.runBridge = sup.runBridgeCommand
	sup.run = sup.runLoop
	return sup
}

func (s *Supervisor) bridgeEnv(session string) []string {
	if s.needs.BridgeEnv == nil {
		return nil
	}
	return s.needs.BridgeEnv(session)
}
