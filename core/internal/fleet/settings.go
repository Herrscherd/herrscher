package fleet

import (
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrNoProjects names a list of allowed projects that holds none.
	ErrNoProjects = localized.NewSentinel(clitext.HostFaultProjectsEmpty, "--allow-project needs at least one project name, or pass --allow-all-projects to allow every project")
	// ErrProjectsRequired reports a new host that does not say which projects it may run.
	ErrProjectsRequired = localized.NewSentinel(clitext.HostFaultProjectsRequired, "host add needs --allow-project or --allow-all-projects: say which projects the host may run")
	// ErrProjectName names an allowed project whose name no project can have.
	ErrProjectName = localized.NewSentinel(clitext.HostFaultProjectName, "a project name is not valid: letters, digits, _ . and - only, no comma")
	// ErrSessionLimit names a session limit that is not a whole number, zero for no cap.
	ErrSessionLimit = localized.NewSentinel(clitext.HostFaultMaxInvalid, "max-sessions must be a whole number, zero for no cap")
	// ErrNotEphemeral reports an hourly price or a start time on a host that is not ephemeral.
	ErrNotEphemeral = localized.NewSentinel(clitext.HostFaultEphemeralNeeded, "--hourly-price, --start-at and --start-command need an ephemeral host: pass --ephemeral true")
	// ErrCurrencyAlone reports a currency on a host that has no hourly price.
	ErrCurrencyAlone = localized.NewSentinel(clitext.HostFaultCurrencyWithoutPrice, "--currency needs an hourly price: pass --hourly-price with it")
	// ErrNothingToChange reports a change of settings that names none.
	ErrNothingToChange = localized.NewSentinel(clitext.HostFaultSetNothing, "host set needs at least one change: --allow-project, --allow-all-projects, --max-sessions or --when-full")
)

var projectNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// ProjectAccess says which projects a host may run: all of them, or the ones it names.
type ProjectAccess struct {
	all   bool
	names []string
}

// EveryProject lets a host run every project.
func EveryProject() ProjectAccess {
	return ProjectAccess{all: true}
}

// OnlyProjects lets a host run the projects of names and no other.
func OnlyProjects(names []string) (ProjectAccess, error) {
	for _, name := range names {
		if !projectNamePattern.MatchString(name) {
			return ProjectAccess{}, fmt.Errorf("%w: %q", ErrProjectName, name)
		}
	}
	if len(names) == 0 {
		return ProjectAccess{}, ErrNoProjects
	}
	return ProjectAccess{names: names}, nil
}

// ParseSessionLimit reads how many sessions a host runs at once. Zero is no cap.
func ParseSessionLimit(text string) (int, error) {
	limit, err := strconv.Atoi(text)
	if err != nil || limit < 0 {
		return 0, ErrSessionLimit
	}
	return limit, nil
}

// PriceChange replaces the hourly price of a host. A nil part keeps the one it has, and an empty Amount drops the price.
type PriceChange struct {
	Amount   *string
	Currency *string
}

// StartChange replaces the time an ephemeral host started. A nil At drops it.
type StartChange struct {
	At *time.Time
}

// Change holds the settings to replace on a host. A nil field leaves the setting as it is.
type Change struct {
	Projects     *ProjectAccess
	MaxSessions  *int
	WhenFull     *FullPolicy
	Ephemeral    *bool
	Price        *PriceChange
	Start        *StartChange
	StartCommand *[]string
}

// Empty reports whether the change names no setting.
func (c Change) Empty() bool {
	return c == Change{}
}

// Apply writes the change on host. It refuses a price or a start time on a host that is not ephemeral once changed.
func (c Change) Apply(host *Host) error {
	if c.Projects != nil {
		host.Projects, host.AllProjects = c.Projects.names, c.Projects.all
	}
	if c.MaxSessions != nil {
		host.MaxSessions = *c.MaxSessions
	}
	if c.WhenFull != nil {
		host.WhenFull = *c.WhenFull
	}
	if c.Ephemeral != nil {
		host.Ephemeral = *c.Ephemeral
	}
	if c.Price != nil {
		if err := c.Price.apply(host); err != nil {
			return err
		}
	}
	if c.Start != nil {
		host.StartAt = c.Start.At
	}
	if c.StartCommand != nil {
		host.StartCommand = *c.StartCommand
	}
	if !host.Ephemeral && (host.HourlyPrice != nil || host.StartAt != nil || len(host.StartCommand) > 0) {
		return ErrNotEphemeral
	}
	return nil
}
