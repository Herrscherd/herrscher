package lifecycle

import (
	"context"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
)

// Sessions reads the recorded sessions and the defaults a new one takes.
type Sessions interface {
	Find(name string) (Session, bool)
	Count() int
	Ancestry(name string) []string
	Home() home.Ref
	Title(name string) string
	Defaults() Defaults
}

// Defaults are the settings of the instance a new session takes when neither its caller nor its agent chose.
type Defaults struct {
	Approvals   string
	SessionCost float64
}

// Agents reads what the agents set for the sessions they run.
type Agents interface {
	Profile(name string) (Profile, bool)
}

// Profile is what an agent sets for its sessions. The zero profile sets nothing.
type Profile struct {
	Host        string
	Backend     string
	Cmd         string
	SessionCost float64
}

// Projects says what the caller may do with the projects, and where a project runs. An empty host is this machine.
type Projects interface {
	Named(name string) bool
	Caller(ctx context.Context) (Owner, error)
	CheckWriter(ctx context.Context, project string) error
	HostFor(project, requested string) (string, error)
	CheckOn(host, project string) error
}

// Rooms gives the machines a session can run on, and waits for a free place there.
type Rooms interface {
	Take(ctx context.Context, host, session, project string) (Room, error)
	TakeBack(ctx context.Context, host string) (Room, error)
}

// Room is a place held on a machine. It is given back by Release, unless a session was recorded in it.
type Room interface {
	Add(session Session) error
	Resume(session string) error
	Release()
}

// Processes runs the backends of the recorded sessions.
type Processes interface {
	Start(session string) error
	Stop(session string) error
	Restart(session string) error
}

// Approvals knows which approval modes the backends hold.
type Approvals interface {
	CheckMode(mode string) error
	CheckSession(session, vendor, mode string) error
	Ungated(vendor string) error
	Gated(vendor string) bool
}

// Provisioning is a session being created whose folder is ready and holds nothing of its backend yet. Launch says what the session starts once the profile of its agent is known.
type Provisioning struct {
	Session       string
	Agent         string
	Parent        string
	Host          string
	Folder        string
	Language      string
	AsksApprovals bool
	Launch        func(ctx context.Context, profile Profile) (Launched, error)
}

// Launched is what a session starts: the kind of its backend, and whether its approvals go through a hook of that backend.
type Launched struct {
	Kind  string
	Gated bool
}

// Provisioned is what a new session was given. HookErr is why its approvals hook could not be written, when the session starts all the same.
type Provisioned struct {
	Servers ServerChoice
	HookErr error
}

// ServerChoice is what the role of an agent kept of its MCP servers. Applied is false when no role filtered them.
type ServerChoice struct {
	Applied bool
	Role    string
	Kept    []string
	Dropped []string
}

// Folders writes what the backend of a session reads in its folder.
type Folders interface {
	Provision(ctx context.Context, asked Provisioning) (Provisioned, error)
	Refresh(ctx context.Context, session string) error
}

// Notices announces what happens to a session on the gateways that serve its conversation.
type Notices interface {
	Notify(ctx context.Context, session string, under home.Ref, gateways []string, channel string, lang i18n.Language, notice contracts.Notice)
}

// Needs is what a Desk works with. Every field is required.
type Needs struct {
	Sessions        Sessions
	Agents          Agents
	Projects        Projects
	Rooms           Rooms
	Processes       Processes
	Approvals       Approvals
	Folders         Folders
	Notices         Notices
	Homes           *home.Desk
	Places          *workplace.Desk
	Launches        *launch.Chooser
	DefaultGateways []string
	Language        func() i18n.Language
	Now             func() time.Time
	Log             *slog.Logger
}

// Desk runs the life of the sessions.
type Desk struct {
	Needs
}

// New returns a Desk that works with needs.
func New(needs Needs) *Desk {
	return &Desk{Needs: needs}
}

func (d *Desk) languageOf(recorded string) i18n.Language {
	lang, err := i18n.ParseLanguage(recorded)
	if err != nil {
		return i18n.Resolve(d.Language())
	}
	return lang
}

func (d *Desk) warnIfFailed(err error, action, session string) {
	if err != nil {
		d.Log.Warn("best effort step failed", "action", action, "session", session, "err", err)
	}
}
