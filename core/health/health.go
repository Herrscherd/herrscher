// Package health is the model of `herrscher health`: the checks the daemon runs,
// their aggregate and the exit code a client derives from it.
package health

import (
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const (
	// ServiceDaemon names the check of the daemon itself, in [GroupCore].
	ServiceDaemon = "daemon"
	// ServiceProxy names the check of the key proxy, in [GroupCore].
	ServiceProxy = "proxy"
	// ServiceSelfTools names the check of the MCP server sessions get, in [GroupCore].
	ServiceSelfTools = "self-tools"
	// ServiceRTK names the check of the rtk CLI that condenses agent command output, in [GroupCore].
	ServiceRTK = "rtk"
	// ServiceConfig names the check of the config.json values the daemon did not accept, in [GroupCore].
	ServiceConfig = "config"
	// ServiceRemoteMemory names the check of the memory that runs in a process of its own, in [GroupMemory].
	ServiceRemoteMemory = "remote-memory"
	// ConnectorSuffix ends the name of the check of a connector family in
	// [GroupCore]: the family, then this suffix, such as drives.
	ConnectorSuffix = "s"
)

// Check is one service checked, for one account when the service has accounts.
type Check struct {
	Group          Group
	Name           string
	Account        contracts.ProfileName
	Default        bool
	DisplayName    string
	ShortName      string
	Maker          string
	Access         string
	Logo           string
	ThreadPerAgent bool
	Report         contracts.ProbeReport
	Facts          Facts
}

// Facts are what the host knows about one of its own services, rendered by the
// client next to the report when the report carries no detail.
type Facts struct {
	Socket              string
	Listen              string
	Providers           int
	Pool                *Pool
	TimedOut            time.Duration
	Compaction          *Compaction
	CompactionSucceeded *Compaction
	CompactionFailed    *Compaction
	CompactionKey       *CompactionKey
	CompactionPartial   bool
	CompactionUnknown   bool
	Forge               *Forge
	ForgeReset          time.Time
	SelfTools           *SelfTools
	RTK                 *RTK
	Connector           *Connector
	RemoteMemory        *RemoteMemory
	Backend             *Backend
	ConfigIgnored       []ConfigValue
}

// ConfigValue is a config.json value the daemon did not accept: the dotted key, the value quoted and cut short, why it was refused and the name of the fallback it reads instead (unset, off or ask).
type ConfigValue struct {
	Key      string
	Value    string
	Reason   string
	Fallback string
}

// RTK is the state of the rtk CLI: whether it is on the PATH, its version, and whether the operator's own backend settings already run it through a hook.
type RTK struct {
	Present  bool
	Version  string
	UserHook bool
}

// Connector is what the check of a connector family found: the number of
// instances connected and, for a connector that drives a command, the version
// of that command, or the command that did not run and the catalog key of
// what the operator does about it. Name is the name of the check, such as
// drives.
type Connector struct {
	Name    string
	Version string
	Command string
	Remedy  string
	Count   int
}

// RemoteMemory is the instance that serves the daemon and its address, empty when none does, and why the memory refuses every session or the new ones.
type RemoteMemory struct {
	Instance string
	Addr     string
	Reason   *Reason
}

// Reason is the catalog key and params of the sentence that says why, and the cause in English when the sentence does not hold it.
type Reason struct {
	Key    clitext.Key
	Params clitext.Params
	Cause  string
}

// Backend is what the host knows about one provider: its command line tool, whether the configuration leaves it on, and its login when a probe found one.
type Backend struct {
	CLI            *CLI
	Enabled        *bool
	Login          Login
	WaitingSession *WaitingSession
}

// WaitingSession is the session whose last turn failed because its account is not signed in and that has not run since.
type WaitingSession struct {
	Session string
	Account string
}

// CLI is the command line tool a provider runs: the command, where it resolves on this host (empty when it does not), and whether the command comes from the environment or from the module default.
type CLI struct {
	Command string
	Path    string
	Origin  CLIOrigin
	Channel string
	Version string
	Install []string
}

const (
	// ChannelNPM is the channel of a command installed by npm globally.
	ChannelNPM = "npm global"
	// ChannelHomebrew is the channel of a command installed by Homebrew.
	ChannelHomebrew = "Homebrew"
)

// CLIOrigin says where the command of a provider comes from.
type CLIOrigin string

const (
	// CLIFromEnv is a command read from the environment variable of the setting.
	CLIFromEnv CLIOrigin = "env"
	// CLIFromDefault is the command the module declares when the environment does not set one.
	CLIFromDefault CLIOrigin = "default"
)

// Login is the connection state of a provider when a probe found one.
type Login string

const (
	// LoginConnected means the provider answered that it is signed in.
	LoginConnected Login = "connected"
	// LoginSignedOut means the provider answered that it is not signed in.
	LoginSignedOut Login = "signed_out"
)

// SelfTools is what a session's herrscher MCP server lists: whether sessions get it, the exposure, the tools and the bytes their declarations add to each turn. PluginWritesUnknown is the value of PluginWritesFrom that is none of allow and ask, read as ask.
type SelfTools struct {
	PluginWrites        string
	PluginWritesUnknown string
	PluginWritesFrom    string
	Enabled             bool
	Exposure            string
	Tools               int
	SchemaBytes         int
	Tokens              int
	Agents              []string
	DefaultUse          bool
	Missing             []string
}

// TurnBytes is what the declarations add to each turn of a session: their size when sessions get the server, nothing otherwise.
func (s SelfTools) TurnBytes() int {
	if !s.Enabled {
		return 0
	}
	return s.SchemaBytes
}

// RateLimitReset is the time the forge rate limit lifts, whichever state the forge
// is in: the reset of the quota it reported when the connection answered, the reset
// of the refusal when it gave no connection, and zero when neither named one.
func (f Facts) RateLimitReset() time.Time {
	if codeForge := f.Forge; codeForge != nil && codeForge.Quota != nil && !codeForge.Quota.Reset.IsZero() {
		return codeForge.Quota.Reset
	}
	return f.ForgeReset
}

// Forge is the state of the code forge at the probe: the token source and the
// account behind it, the rate limit it reports, and the right the account holds on
// the repository of the checkout. Quota is nil when the forge reported no rate
// limit, Repo is empty when the checkout names no repository on the forge, and
// Permission is nil when that right could not be read.
type Forge struct {
	Source     forge.TokenSource
	Login      string
	Quota      *Quota
	Repo       string
	Permission *forge.RepoPermission
	RepoErr    string
}

// Quota is the rate limit of the forge: the requests left in the window, and when
// the window resets.
type Quota struct {
	Remaining int
	Reset     time.Time
}

// Compaction is a run of a compaction stage the host recorded. A failed run carries the
// clitext key of its error class in Key, empty when the run left no note.
type Compaction struct {
	At      time.Time
	Outcome contracts.CompactOutcome
	Key     clitext.Key
}

// CompactionKey is the API key a compaction stage reads from the environment: its
// name, and whether it is set. The value is never read into the report.
type CompactionKey struct {
	Env     string
	Present bool
}

// Pool is the state of one provider key pool of the key proxy.
type Pool struct {
	Keys       int
	Usable     int
	LastStatus int
	CoolingFor time.Duration
}

// Cooling returns how many keys of the pool are cooling down.
func (p Pool) Cooling() int {
	return p.Keys - p.Usable
}

// Daemon describes the daemon that ran the checks.
type Daemon struct {
	PID     int
	Started time.Time
	Socket  string
	Version string
}

// Snapshot is one complete health run, as the daemon answers it.
type Snapshot struct {
	Daemon       Daemon
	ProbedAt     time.Time
	Elapsed      time.Duration
	Checks       []Check
	CompactStack []string
	Language     string
}

// Service returns the name a client selects the check by: the plugin name, and
// the account after a colon when the check is for a named account.
func (c Check) Service() string {
	if c.Account == "" {
		return c.Name
	}
	return c.Name + ":" + string(c.Account)
}

// Matches reports whether service names this check: its [Check.Service], or its
// plain name, compared without case.
func (c Check) Matches(service string) bool {
	return strings.EqualFold(c.Service(), service) || strings.EqualFold(c.Name, service)
}

// Find returns the checks service names, in report order.
func (s Snapshot) Find(service string) []Check {
	var found []Check
	for index := range s.Checks {
		if s.Checks[index].Matches(service) {
			found = append(found, s.Checks[index])
		}
	}
	return found
}

// Summary is the aggregate of a set of checks.
type Summary struct {
	Counts map[contracts.HealthState]int
	Worst  contracts.HealthState
}

// Summarize counts the checks per state and keeps the worst one.
func Summarize(checks []Check) Summary {
	summary := Summary{Counts: make(map[contracts.HealthState]int, len(contracts.HealthStates())), Worst: contracts.HealthOff}
	states := make([]contracts.HealthState, 0, len(checks))
	for index := range checks {
		state := Settled(checks[index].Report).State
		summary.Counts[state]++
		states = append(states, state)
	}
	summary.Worst = contracts.WorstHealth(states...)
	return summary
}

// Count returns how many checks ended in state.
func (s Summary) Count(state contracts.HealthState) int {
	return s.Counts[state]
}

// Watched returns how many checks can fail, every check but the ones that are
// off.
func (s Summary) Watched() int {
	total := 0
	for state, count := range s.Counts {
		if state != contracts.HealthOff {
			total += count
		}
	}
	return total
}

// ExitCode returns the exit code the summary maps to.
func (s Summary) ExitCode() ExitCode {
	switch s.Worst {
	case contracts.HealthDown:
		return ExitDown
	case contracts.HealthDegraded:
		return ExitDegraded
	case contracts.HealthOK, contracts.HealthOff, contracts.HealthUnknown:
		return ExitHealthy
	}
	return ExitHealthy
}

// Settled returns report with a state: a report a probe left without one is
// down, since it is not a report at all.
func Settled(report contracts.ProbeReport) contracts.ProbeReport {
	if _, err := report.State.MarshalText(); err != nil {
		report.State = contracts.HealthDown
	}
	return report
}

// ExitCode is the exit status of `herrscher health`.
type ExitCode int

const (
	// ExitHealthy is nothing degraded and nothing down.
	ExitHealthy ExitCode = 0
	// ExitDown is something down, or a daemon that cannot be reached.
	ExitDown ExitCode = 1
	// ExitDegraded is a worst state of degraded.
	ExitDegraded ExitCode = 2
)
