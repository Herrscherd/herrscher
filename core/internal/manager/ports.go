package manager

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type agentStore interface {
	Get(name string) (agent.Agent, bool)
	Default() (string, error)
}

// Approvals knows which approval modes the backends of the sessions hold.
type Approvals interface {
	CheckMode(mode string) error
	CheckSession(session, vendor, mode string) error
	Ungated(vendor string) error
	Gated(vendor string) bool
}

const supervisorGrace = 5 * time.Second

type supervisor interface {
	StartWithin(s state.Session, grace time.Duration) error
	StopWithin(name string, grace time.Duration) error
	RestartWithin(s state.Session, grace time.Duration) error
}

// HostRoomWait bounds the wait for a free room on a host before a session is placed or resumed there.
const HostRoomWait = 10 * time.Minute

// Hosts says what the machines take, by the name of their host, empty for this one. Ready and ReadyForSession hold a place on the host, which the caller releases unless it records the session with it. CheckProject refuses a project without contacting the host.
type Hosts interface {
	Ready(ctx context.Context, name string) (*state.HostSlot, error)
	ReadyForSession(ctx context.Context, name, session, project string) (*state.HostSlot, error)
	CheckProject(name, project string) error
}

type noticeRouter interface {
	Notify(ctx context.Context, session string, current home.Ref, gateways []string, channelID string, lang i18n.Language, notice contracts.Notice)
}

type projectChanges interface {
	ProjectChanged(session, project string, notice contracts.Notice)
}

// Provisioning is a session being created whose folder is ready and holds nothing of its backend yet. Launch says what the session starts once the profile of its agent is known: the zero profile when it has none.
type Provisioning struct {
	Session       string
	Agent         string
	Parent        string
	Host          string
	Folder        string
	Language      string
	AsksApprovals bool
	Launch        func(ctx context.Context, profile agent.Agent) (Launched, error)
}

// Launched is what a session starts: the kind of its backend, and whether its approvals go through a hook of that backend.
type Launched struct {
	Kind  string
	Gated bool
}

// Provisioned is what a new session was given. HookErr is why its approvals hook could not be written, when the session starts all the same.
type Provisioned struct {
	Selection agent.MCPSelection
	HookErr   error
}

// Folders writes what the backend of a session reads in its folder. WriteLimit is the longest a write takes.
type Folders interface {
	Provision(ctx context.Context, asked Provisioning) (Provisioned, error)
	Refresh(ctx context.Context, name string) error
	WriteLimit() time.Duration
}
