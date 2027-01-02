package health

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/compactwire"
)

// ErrMalformed reports a health answer that cannot be decoded.
var ErrMalformed = errors.New("health answer malformed")

type wireSnapshot struct {
	PID      int         `json:"pid"`
	Started  time.Time   `json:"started"`
	Socket   string      `json:"socket"`
	Version  string      `json:"version,omitempty"`
	ProbedAt time.Time   `json:"probed_at"`
	Elapsed  int64       `json:"elapsed_ns"`
	Checks   []wireCheck `json:"checks"`
	Stack    []string    `json:"compact_stack,omitempty"`
	Language string      `json:"language,omitempty"`
}

type wireCheck struct {
	Group          Group                 `json:"group"`
	Name           string                `json:"name"`
	Account        string                `json:"account,omitempty"`
	Default        bool                  `json:"default,omitempty"`
	DisplayName    string                `json:"display_name,omitempty"`
	ShortName      string                `json:"short_name,omitempty"`
	Maker          string                `json:"maker,omitempty"`
	Access         string                `json:"access,omitempty"`
	Logo           string                `json:"logo,omitempty"`
	ThreadPerAgent bool                  `json:"thread_per_agent,omitempty"`
	State          contracts.HealthState `json:"state"`
	Latency        int64                 `json:"latency_ns,omitempty"`
	Detail         string                `json:"detail,omitempty"`
	Remedy         string                `json:"remedy,omitempty"`
	Socket         string                `json:"socket,omitempty"`
	Listen         string                `json:"listen,omitempty"`
	Providers      int                   `json:"providers,omitempty"`
	Pool           *wirePool             `json:"pool,omitempty"`
	TimedOut       int64                 `json:"timed_out_ns,omitempty"`
	Compaction     *wireCompaction       `json:"compaction,omitempty"`
	Partial        bool                  `json:"compaction_partial,omitempty"`
	Unknown        bool                  `json:"compaction_unknown,omitempty"`
	ForgeReset     time.Time             `json:"forge_reset,omitzero"`
	Forge          *wireForge            `json:"forge,omitempty"`
	SelfTools      *wireSelfTools        `json:"self_tools,omitempty"`
	RTK            *wireRTK              `json:"rtk,omitempty"`
	Connector      *wireConnector        `json:"connector,omitempty"`
	RemoteMemory   *wireRemoteMemory     `json:"remote_memory,omitempty"`
	Backend        *wireBackend          `json:"backend,omitempty"`
	Ignored        []wireConfigValue     `json:"config_ignored,omitempty"`
}

type wireConfigValue struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	Reason   string `json:"reason"`
	Fallback string `json:"fallback"`
}

type wireRTK struct {
	Present  bool   `json:"present"`
	Version  string `json:"version,omitempty"`
	UserHook bool   `json:"user_hook,omitempty"`
}

type wireBackend struct {
	CLI            *wireCLI            `json:"cli,omitempty"`
	Enabled        *bool               `json:"enabled,omitempty"`
	Login          string              `json:"login,omitempty"`
	WaitingSession *wireWaitingSession `json:"waiting_session,omitempty"`
}

type wireWaitingSession struct {
	Session string `json:"session"`
	Account string `json:"account,omitempty"`
}

type wireCLI struct {
	Command string   `json:"command"`
	Path    string   `json:"path,omitempty"`
	Origin  string   `json:"origin"`
	Channel string   `json:"channel,omitempty"`
	Version string   `json:"version,omitempty"`
	Install []string `json:"install,omitempty"`
}

type wireConnector struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Command string `json:"command,omitempty"`
	Remedy  string `json:"remedy,omitempty"`
	Count   int    `json:"count"`
}

type wireRemoteMemory struct {
	Instance string      `json:"instance,omitempty"`
	Addr     string      `json:"addr,omitempty"`
	Reason   *wireReason `json:"reason,omitempty"`
}

type wireReason struct {
	Key    clitext.Key    `json:"key"`
	Params clitext.Params `json:"params,omitempty"`
	Cause  string         `json:"cause,omitempty"`
}

type wireSelfTools struct {
	PluginWrites        string   `json:"plugin_writes,omitempty"`
	PluginWritesUnknown string   `json:"plugin_writes_unknown,omitempty"`
	PluginWritesFrom    string   `json:"plugin_writes_from,omitempty"`
	Enabled             bool     `json:"enabled"`
	Exposure            string   `json:"exposure"`
	Tools               int      `json:"tools"`
	SchemaBytes         int      `json:"schema_bytes"`
	Tokens              int      `json:"tokens,omitempty"`
	Agents              []string `json:"agents,omitempty"`
	DefaultUse          bool     `json:"default_use"`
}

type wireForge struct {
	Source     forge.TokenSource     `json:"source"`
	Login      string                `json:"login,omitempty"`
	Quota      *wireQuota            `json:"quota,omitempty"`
	Repo       string                `json:"repo,omitempty"`
	Permission *forge.RepoPermission `json:"permission,omitempty"`
	RepoErr    string                `json:"repo_err,omitempty"`
}

type wireQuota struct {
	Remaining int       `json:"remaining"`
	Reset     time.Time `json:"reset"`
}

type wireCompaction struct {
	At      time.Time                `json:"at"`
	Outcome contracts.CompactOutcome `json:"outcome"`
}

type wirePool struct {
	Keys       int   `json:"keys"`
	Usable     int   `json:"usable"`
	LastStatus int   `json:"last_status,omitempty"`
	CoolingFor int64 `json:"cooling_for_ns,omitempty"`
}

// Encode writes snapshot in its wire form. A report without a state goes out
// down, and every notice goes out in the compaction notice encoding, so its
// arguments survive the trip.
func Encode(snapshot Snapshot) ([]byte, error) {
	wire := wireSnapshot{
		PID:      snapshot.Daemon.PID,
		Started:  snapshot.Daemon.Started,
		Socket:   snapshot.Daemon.Socket,
		Version:  snapshot.Daemon.Version,
		ProbedAt: snapshot.ProbedAt,
		Elapsed:  int64(snapshot.Elapsed),
		Stack:    snapshot.CompactStack,
		Language: snapshot.Language,
		Checks:   make([]wireCheck, 0, len(snapshot.Checks)),
	}
	for index := range snapshot.Checks {
		check := snapshot.Checks[index]
		encoded, err := encodeCheck(check)
		if err != nil {
			return nil, err
		}
		wire.Checks = append(wire.Checks, encoded)
	}
	out, err := json.Marshal(wire)
	if err != nil {
		return nil, fmt.Errorf("health snapshot: %w", err)
	}
	return out, nil
}

func encodeCheck(check Check) (wireCheck, error) {
	report := Settled(check.Report)
	detail, err := compactwire.EncodeNotice(report.Detail)
	if err != nil {
		return wireCheck{}, fmt.Errorf("health check %s detail: %w", check.Service(), err)
	}
	remedy, err := compactwire.EncodeNotice(report.Remedy)
	if err != nil {
		return wireCheck{}, fmt.Errorf("health check %s remedy: %w", check.Service(), err)
	}
	wire := wireCheck{
		Group:          check.Group,
		Name:           check.Name,
		Account:        string(check.Account),
		Default:        check.Default,
		DisplayName:    check.DisplayName,
		ShortName:      check.ShortName,
		Maker:          check.Maker,
		Access:         check.Access,
		Logo:           check.Logo,
		ThreadPerAgent: check.ThreadPerAgent,
		State:          report.State,
		Latency:        int64(report.Latency),
		Detail:         detail,
		Remedy:         remedy,
		Socket:         check.Facts.Socket,
		Listen:         check.Facts.Listen,
		Providers:      check.Facts.Providers,
		TimedOut:       int64(check.Facts.TimedOut),
		Partial:        check.Facts.CompactionPartial,
		Unknown:        check.Facts.CompactionUnknown,
		ForgeReset:     check.Facts.ForgeReset,
	}
	if rtk := check.Facts.RTK; rtk != nil {
		wire.RTK = &wireRTK{Present: rtk.Present, Version: rtk.Version, UserHook: rtk.UserHook}
	}
	if self := check.Facts.SelfTools; self != nil {
		wire.SelfTools = &wireSelfTools{PluginWrites: self.PluginWrites, PluginWritesUnknown: self.PluginWritesUnknown, PluginWritesFrom: self.PluginWritesFrom, Enabled: self.Enabled, Exposure: self.Exposure, Tools: self.Tools, SchemaBytes: self.SchemaBytes, Tokens: self.Tokens, Agents: self.Agents, DefaultUse: self.DefaultUse}
	}
	if connector := check.Facts.Connector; connector != nil {
		wire.Connector = (*wireConnector)(connector)
	}
	wire.RemoteMemory = wireRemoteMemoryOf(check.Facts.RemoteMemory)
	wire.Backend = wireBackendOf(check.Facts.Backend)
	if pool := check.Facts.Pool; pool != nil {
		wire.Pool = &wirePool{Keys: pool.Keys, Usable: pool.Usable, LastStatus: pool.LastStatus, CoolingFor: int64(pool.CoolingFor)}
	}
	if last := check.Facts.Compaction; last != nil {
		wire.Compaction = &wireCompaction{At: last.At, Outcome: last.Outcome}
	}
	for _, value := range check.Facts.ConfigIgnored {
		wire.Ignored = append(wire.Ignored, wireConfigValue(value))
	}
	wire.Forge = wireForgeOf(check.Facts.Forge)
	return wire, nil
}

// Decode reads a snapshot written by [Encode]. An answer it cannot read returns
// an error matching [ErrMalformed].
func Decode(data []byte) (Snapshot, error) {
	var wire wireSnapshot
	if err := json.Unmarshal(data, &wire); err != nil {
		return Snapshot{}, errors.Join(ErrMalformed, err)
	}
	snapshot := Snapshot{
		Daemon:       Daemon{PID: wire.PID, Started: wire.Started, Socket: wire.Socket, Version: wire.Version},
		ProbedAt:     wire.ProbedAt,
		Elapsed:      time.Duration(wire.Elapsed),
		Checks:       make([]Check, 0, len(wire.Checks)),
		CompactStack: wire.Stack,
		Language:     wire.Language,
	}
	for index := range wire.Checks {
		check, err := decodeCheck(wire.Checks[index])
		if err != nil {
			return Snapshot{}, errors.Join(ErrMalformed, err)
		}
		snapshot.Checks = append(snapshot.Checks, check)
	}
	return snapshot, nil
}

func decodeCheck(wire wireCheck) (Check, error) {
	detail, err := compactwire.DecodeNotice(wire.Detail)
	if err != nil {
		return Check{}, err
	}
	remedy, err := compactwire.DecodeNotice(wire.Remedy)
	if err != nil {
		return Check{}, err
	}
	check := Check{
		Group:          wire.Group,
		Name:           wire.Name,
		Account:        contracts.ProfileName(wire.Account),
		Default:        wire.Default,
		DisplayName:    wire.DisplayName,
		ShortName:      wire.ShortName,
		Maker:          wire.Maker,
		Access:         wire.Access,
		Logo:           wire.Logo,
		ThreadPerAgent: wire.ThreadPerAgent,
		Report:         contracts.ProbeReport{State: wire.State, Latency: time.Duration(wire.Latency), Detail: detail, Remedy: remedy},
		Facts: Facts{
			Socket:            wire.Socket,
			Listen:            wire.Listen,
			Providers:         wire.Providers,
			TimedOut:          time.Duration(wire.TimedOut),
			CompactionPartial: wire.Partial,
			CompactionUnknown: wire.Unknown,
			ForgeReset:        wire.ForgeReset,
		},
	}
	if rtk := wire.RTK; rtk != nil {
		check.Facts.RTK = &RTK{Present: rtk.Present, Version: rtk.Version, UserHook: rtk.UserHook}
	}
	if self := wire.SelfTools; self != nil {
		check.Facts.SelfTools = &SelfTools{PluginWrites: self.PluginWrites, PluginWritesUnknown: self.PluginWritesUnknown, PluginWritesFrom: self.PluginWritesFrom, Enabled: self.Enabled, Exposure: self.Exposure, Tools: self.Tools, SchemaBytes: self.SchemaBytes, Tokens: self.Tokens, Agents: self.Agents, DefaultUse: self.DefaultUse}
	}
	if connector := wire.Connector; connector != nil {
		check.Facts.Connector = (*Connector)(connector)
	}
	check.Facts.RemoteMemory = remoteMemoryOf(wire.RemoteMemory)
	check.Facts.Backend = backendOf(wire.Backend)
	if pool := wire.Pool; pool != nil {
		check.Facts.Pool = &Pool{Keys: pool.Keys, Usable: pool.Usable, LastStatus: pool.LastStatus, CoolingFor: time.Duration(pool.CoolingFor)}
	}
	if last := wire.Compaction; last != nil {
		check.Facts.Compaction = &Compaction{At: last.At, Outcome: last.Outcome}
	}
	for _, value := range wire.Ignored {
		check.Facts.ConfigIgnored = append(check.Facts.ConfigIgnored, ConfigValue(value))
	}
	check.Facts.Forge = forgeOf(wire.Forge)
	return check, nil
}

func wireForgeOf(codeForge *Forge) *wireForge {
	if codeForge == nil {
		return nil
	}
	wire := &wireForge{Source: codeForge.Source, Login: codeForge.Login, Repo: codeForge.Repo, Permission: codeForge.Permission, RepoErr: codeForge.RepoErr}
	if codeForge.Quota != nil {
		wire.Quota = &wireQuota{Remaining: codeForge.Quota.Remaining, Reset: codeForge.Quota.Reset}
	}
	return wire
}

func forgeOf(wire *wireForge) *Forge {
	if wire == nil {
		return nil
	}
	codeForge := &Forge{Source: wire.Source, Login: wire.Login, Repo: wire.Repo, Permission: wire.Permission, RepoErr: wire.RepoErr}
	if wire.Quota != nil {
		codeForge.Quota = &Quota{Remaining: wire.Quota.Remaining, Reset: wire.Quota.Reset}
	}
	return codeForge
}

func wireRemoteMemoryOf(remote *RemoteMemory) *wireRemoteMemory {
	if remote == nil {
		return nil
	}
	return &wireRemoteMemory{Instance: remote.Instance, Addr: remote.Addr, Reason: (*wireReason)(remote.Reason)}
}

func remoteMemoryOf(wire *wireRemoteMemory) *RemoteMemory {
	if wire == nil {
		return nil
	}
	return &RemoteMemory{Instance: wire.Instance, Addr: wire.Addr, Reason: (*Reason)(wire.Reason)}
}

func wireBackendOf(backend *Backend) *wireBackend {
	if backend == nil {
		return nil
	}
	wire := &wireBackend{Enabled: backend.Enabled, Login: string(backend.Login), WaitingSession: waitingSessionOf(backend.WaitingSession)}
	if cli := backend.CLI; cli != nil {
		wire.CLI = &wireCLI{Command: cli.Command, Path: cli.Path, Origin: string(cli.Origin), Channel: cli.Channel, Version: cli.Version, Install: slices.Clone(cli.Install)}
	}
	return wire
}

func backendOf(wire *wireBackend) *Backend {
	if wire == nil {
		return nil
	}
	backend := &Backend{Enabled: wire.Enabled, Login: Login(wire.Login), WaitingSession: waitingSessionFrom(wire.WaitingSession)}
	if cli := wire.CLI; cli != nil {
		backend.CLI = &CLI{Command: cli.Command, Path: cli.Path, Origin: CLIOrigin(cli.Origin), Channel: cli.Channel, Version: cli.Version, Install: slices.Clone(cli.Install)}
	}
	return backend
}

func waitingSessionOf(waiting *WaitingSession) *wireWaitingSession {
	if waiting == nil {
		return nil
	}
	return &wireWaitingSession{Session: waiting.Session, Account: waiting.Account}
}

func waitingSessionFrom(wire *wireWaitingSession) *WaitingSession {
	if wire == nil {
		return nil
	}
	return &WaitingSession{Session: wire.Session, Account: wire.Account}
}
