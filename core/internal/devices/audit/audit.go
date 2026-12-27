// Package audit keeps the trace of the commands linked devices run: one log line, one count and one exported record per command, never its arguments.
package audit

import (
	"context"
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devicelink"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/metrics"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

// UnknownVerb is the verb of a command the registry does not know.
const UnknownVerb = "unknown"

// Outcome says how a command of a device ended. The values are the strings the log, the counts and a collector show.
type Outcome string

// The outcomes a command can end with.
const (
	Accepted      Outcome = "accepted"
	RefusedByRole Outcome = "refused_role"
	RefusedHuman  Outcome = "refused_human"
	Errored       Outcome = "error"
)

// Record is one command a device ran. Verb and Subverb are the names the registry resolved.
type Record struct {
	Device  string
	Name    string
	Role    string
	Route   string
	Verb    string
	Subverb string
	Outcome Outcome
	Started time.Time
	Ended   time.Time
}

// Directory reads the known devices.
type Directory interface {
	ViewDevices(look func(*devices.Registry))
}

// Needs is what the journal is built from. Holder gives the role of a person, Resolve the path of the command some arguments name, and Judge the outcome an error means. Devices and Export may be nil: a device then has no name, and no record leaves the process.
type Needs struct {
	Now     func() time.Time
	Holder  func(authz.Principal) (authz.Holder, error)
	Devices Directory
	Resolve func(args []string) []string
	Judge   func(error) Outcome
	Metrics *metrics.Registry
	Export  func(context.Context, Record)
}

// Journal writes the trace of the commands of the devices.
type Journal struct {
	needs Needs
}

// Call is one command between its start and its end.
type Call struct {
	who     devicelink.Identity
	name    string
	role    authz.Holder
	verb    string
	subverb string
	started time.Time
}

// New returns a journal over needs.
func New(needs Needs) *Journal {
	return &Journal{needs: needs}
}

// Begin opens the trace of the command args names, run by who. The call it returns is to be ended even when the role could not be read.
func (j *Journal) Begin(who devicelink.Identity, args []string) (Call, error) {
	path := j.needs.Resolve(args)
	role, err := j.needs.Holder(who.Principal)
	call := Call{
		who:     who,
		name:    j.deviceName(who.Device),
		role:    role,
		verb:    UnknownVerb,
		started: j.needs.Now(),
	}
	if len(path) > 0 {
		call.verb = path[0]
	}
	if len(path) > 1 {
		call.subverb = path[1]
	}
	return call, err
}

func (j *Journal) deviceName(device devices.DeviceID) string {
	if j.needs.Devices == nil {
		return ""
	}
	name := ""
	j.needs.Devices.ViewDevices(func(registry *devices.Registry) {
		if paired, found := registry.Find(device); found {
			name = paired.Name
		}
	})
	return name
}

// End writes the trace of call, which ended with err.
func (j *Journal) End(ctx context.Context, call Call, err error) {
	j.write(ctx, call, j.needs.Judge(err))
}

// Malformed writes the trace of a request of who that names no command at all.
func (j *Journal) Malformed(ctx context.Context, who devicelink.Identity) {
	call, err := j.Begin(who, nil)
	j.write(ctx, call, Errored)
	obs.LogCleanup(err)
}

func (j *Journal) write(ctx context.Context, call Call, outcome Outcome) {
	record := Record{
		Device:  call.who.Device.String(),
		Name:    call.name,
		Role:    call.role.String(),
		Route:   call.who.Route,
		Verb:    call.verb,
		Subverb: call.subverb,
		Outcome: outcome,
		Started: call.started,
		Ended:   j.needs.Now(),
	}
	slog.Info(
		"device command",
		"device", record.Device,
		"name", record.Name,
		"role", record.Role,
		"route", record.Route,
		"verb", record.Verb,
		"subverb", record.Subverb,
		"outcome", string(outcome),
		"duration", record.Ended.Sub(record.Started),
	)
	j.needs.Metrics.DeviceCommand(string(outcome), record.Role)
	if j.needs.Export != nil {
		j.needs.Export(ctx, record)
	}
}
