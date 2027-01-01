package lifecycle

import (
	"context"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const (
	// StopGrace is how long the backend of a session is given to stop by itself.
	StopGrace = 5 * time.Second
	// RoomWait is how long a session waits for a free place on its machine.
	RoomWait = 10 * time.Minute
)

// Sessions reads the recorded sessions and the defaults a new one takes.
type Sessions interface {
	Find(name string) (Session, bool)
	Count() int
	Ancestry(name string) []string
	Home() home.Ref
	Title(name string) string
	Defaults() Defaults
	Parked(name string) int
	Schedules() []schedule.Schedule
	FolderGone(name string) bool
}

// Register keeps the record of the sessions. Remove keeps the account of a session another one opened.
type Register interface {
	Remove(session string) error
	Archive(session string) error
	Rename(session, name string) error
}

// Pauses records why a session is paused.
type Pauses interface {
	Hold(session string, reason pause.Reason) error
	Lift(session string, reason pause.Reason) error
}

// Settings records what a session runs with. A change returns a roster.NotFoundError when the session is gone. RestoreRuntime puts back what prior ran, with its conversation.
type Settings interface {
	SetRuntime(session string, runtime launch.Runtime) error
	RestoreRuntime(prior Session) error
	SetCommand(session, cmd string) error
	SetApprovals(session, mode string) error
	SetSoulFingerprint(session, fingerprint string) error
}

// Memberships records the project of a session, for the caller of ctx. Move says whether the project changed. Attach returns the session as it was, and what puts it back.
type Memberships interface {
	Move(ctx context.Context, session Session, project string) (bool, error)
	Attach(ctx context.Context, session string, placed workplace.Placed) (Session, func() error, error)
}

// Traces keeps the files a session leaves besides its folder: its transcript, its participants and the output it condensed.
type Traces interface {
	Turns(session string, limit int) []transcripts.Entry
	Erase(session string)
	Rename(session, name string) Leftovers
}

// Claims holds a session while something other than a turn uses it: Turn keeps its turns away, and Start its other starts. Both report false when the session is busy.
type Claims interface {
	Turn(session string) (func(), bool)
	Start(session string) (func(), bool)
}

// Defaults are the settings of the instance a new session takes when neither its caller nor its agent chose.
type Defaults struct {
	Approvals   string
	SessionCost float64
}

// Agents reads what the agents set for the sessions they run, and refuses a person the use of an agent.
type Agents interface {
	Profile(name string) (Profile, bool)
	SoulFingerprint(name string) (string, error)
	Require(person, name string) error
}

// Profile is what an agent sets for its sessions. The zero profile sets nothing.
type Profile struct {
	Host        string
	Backend     string
	Cmd         string
	SessionCost float64
}

// Projects says what the caller may do with the projects, and where a project runs. An empty host is this machine. CheckWriter accepts a project nobody created yet, and CheckJoin reports one the caller may not write to as if it did not exist.
type Projects interface {
	Named(name string) bool
	Caller(ctx context.Context) (Owner, error)
	CheckWriter(ctx context.Context, project string) error
	HostFor(project, requested string) (string, error)
	CheckOn(host, project string) error
	CheckSession(ctx context.Context, session Session) error
	CheckMove(ctx context.Context, session Session, project string) error
	CheckJoin(ctx context.Context, project string) error
}

// Rooms gives the machines a session can run on, and waits for a free place there. Keep is the place a session that was not archived still holds.
type Rooms interface {
	Keep() Room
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

// Provisioned is what a new session was given. HookErr is why its approvals hook could not be written, when the session starts all the same. SoulFingerprint is the persona it was given, empty when it has no agent.
type Provisioned struct {
	Servers         ServerChoice
	HookErr         error
	SoulFingerprint string
}

// ServerChoice is what the role of an agent kept of its MCP servers. Applied is false when no role filtered them.
type ServerChoice struct {
	Applied bool
	Role    string
	Kept    []string
	Dropped []string
}

// Folders writes what the backend of a session reads in its folder. Refresh returns an error that is ErrFileRefused when only a file of the person stood in the way, and ErrBackendUndeclared when nothing knows the backend.
type Folders interface {
	Provision(ctx context.Context, asked Provisioning) (Provisioned, error)
	Refresh(ctx context.Context, session string) error
}

// Notices announces what happens to a session on the gateways that serve its conversation.
type Notices interface {
	Notify(ctx context.Context, session string, under home.Ref, gateways []string, channel string, lang i18n.Language, notice contracts.Notice)
}

// Needs is what a Desk works with. Every field is required. PlanRetirement plans what closing a session deletes at the forge before its folder goes, and the function it returns runs once the session is recorded as closed: it returns the sentence that says so, empty when nothing was deleted. RetireProjection returns the copies it set aside.
type Needs struct {
	Sessions         Sessions
	Register         Register
	Pauses           Pauses
	Settings         Settings
	Memberships      Memberships
	Traces           Traces
	Claims           Claims
	Courier          Courier
	PlanRetirement   func(ctx context.Context, session string) func(ctx context.Context) string
	RetireProjection func(ctx context.Context, session string) ([]string, error)
	ProjectChanged   func(session, project string, notice contracts.Notice)
	Agents           Agents
	Projects         Projects
	Rooms            Rooms
	Processes        Processes
	Approvals        Approvals
	Folders          Folders
	Notices          Notices
	Homes            *home.Desk
	Places           *workplace.Desk
	Launches         *launch.Chooser
	DefaultGateways  func() []string
	GatewayCut       func(kind string) bool
	Language         func() i18n.Language
	Now              func() time.Time
	Log              *slog.Logger
}

// Desk runs the life of the sessions.
type Desk struct {
	Needs
}

// New returns a Desk that works with needs.
func New(needs Needs) *Desk {
	return &Desk{Needs: needs}
}

func (d *Desk) find(name string) (Session, error) {
	session, found := d.Sessions.Find(name)
	if !found {
		return Session{}, &roster.NotFoundError{Name: name}
	}
	return session, nil
}

func (d *Desk) languageOf(recorded string) i18n.Language {
	lang, err := i18n.ParseLanguage(recorded)
	if err != nil {
		return i18n.Resolve(d.Language())
	}
	return lang
}

func (d *Desk) startOrWarn(session string) {
	if err := d.Processes.Start(session); err != nil {
		d.Log.Warn("best effort step failed", "action", "start", "session", session, "err", err)
	}
}
