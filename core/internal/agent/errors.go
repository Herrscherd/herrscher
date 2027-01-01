package agent

import (
	"errors"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

var (
	// ErrUnsupportedMCPTransport is returned when an mcp.json entry names a transport the agent cannot use.
	ErrUnsupportedMCPTransport = errors.New("unsupported MCP transport")
	// ErrWorkerModelsIsDirectory is returned when worker-models is a directory rather than a file.
	ErrWorkerModelsIsDirectory = errors.New("worker-models is a directory")
	// ErrWorkerModelsDanglingLink is returned when worker-models is a symbolic link whose target does not exist.
	ErrWorkerModelsDanglingLink = errors.New("worker-models is a dangling symbolic link")
)

// ExistsError reports an attempt to create an agent whose name is already taken.
type ExistsError struct {
	Name string
}

func (e *ExistsError) Error() string {
	return fmt.Sprintf("agent %q already exists", e.Name)
}

// Notice returns the notice that renders ExistsError in the caller's language.
func (e *ExistsError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeAgentExists, Args: []contracts.Arg{contracts.Text("Name", e.Name)}}
}

// InvalidNameError reports an agent name that is not a usable slug.
type InvalidNameError struct {
	Name string
}

func (e *InvalidNameError) Error() string {
	return fmt.Sprintf("invalid agent name %q", e.Name)
}

// Notice returns the notice that renders InvalidNameError in the caller's language.
func (e *InvalidNameError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeAgentInvalidName, Args: []contracts.Arg{contracts.Text("Name", e.Name)}}
}

// NotFoundError reports a reference to an agent that does not exist.
type NotFoundError struct {
	Name string
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("no agent %q", e.Name)
}

// Notice returns the notice that renders NotFoundError in the caller's language.
func (e *NotFoundError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeAgentNotFound, Args: []contracts.Arg{contracts.Text("Name", e.Name)}}
}

// UnknownError reports work asked for an agent that nobody created.
type UnknownError struct {
	Name string
}

func (e *UnknownError) Error() string {
	return fmt.Sprintf("unknown agent %q", e.Name)
}

// Notice returns the notice that renders UnknownError in the caller's language.
func (e *UnknownError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeUnknownAgent, Args: []contracts.Arg{contracts.Text("Name", e.Name)}}
}

// SettingsShapeError reports a settings document whose shape is not the expected one.
type SettingsShapeError struct {
	Path string
	Want string
	Got  any
}

func (e *SettingsShapeError) Error() string {
	return fmt.Sprintf("settings.json: %s is %T, not %s", e.Path, e.Got, e.Want)
}

// ErrBotKeyUnsynced means a bot token is in the daemon environment under a value the vault does not hold, so it cannot be moved.
var ErrBotKeyUnsynced = errors.New("bot token differs from the vault")

// ErrBotKeyShared means a bot token key is shared by several agents, so none of them can move it.
var ErrBotKeyShared = errors.New("bot token key is shared with another agent")

// ErrBotKeyTaken means the bot token key of the new name is already held, so a rename cannot move onto it.
var ErrBotKeyTaken = errors.New("bot token key of the new name is already held")

// BotKeyError reports a rename refused because the bot token key Key cannot move; Cause says why.
type BotKeyError struct {
	Key   string
	Cause error
}

func (e *BotKeyError) Error() string {
	return fmt.Sprintf("bot token key %s: %v", e.Key, e.Cause)
}

// Unwrap returns the reason the key cannot move.
func (e *BotKeyError) Unwrap() error {
	return e.Cause
}

// HasBotError reports a deletion refused on an agent that has its own bot on a gateway.
type HasBotError struct {
	Name string
}

func (e *HasBotError) Error() string {
	return fmt.Sprintf("agent %q has bot tokens", e.Name)
}

// UnknownHostError reports a default host no session can run on.
type UnknownHostError struct {
	Host string
}

func (e *UnknownHostError) Error() string {
	return fmt.Sprintf("no host %q", e.Host)
}

// The parts of an agent an UnreadableError names. PartVoice covers its reply rule, its channels and its budgets.
const (
	PartSoul Part = iota + 1
	PartVoice
	PartSkillsBudget
)

const unknownName = "unknown"

// Part names a part of an agent kept in its home.
type Part int

func (p Part) String() string {
	switch p {
	case PartSoul:
		return "soul"
	case PartVoice:
		return "voice"
	case PartSkillsBudget:
		return "skills budget"
	}
	return unknownName
}

// UnreadableError reports a part of an agent that cannot be read.
type UnreadableError struct {
	Part Part
	Name string
	Err  error
}

func (e *UnreadableError) Error() string {
	return fmt.Sprintf("agent %q: read %s: %v", e.Name, e.Part, e.Err)
}

func (e *UnreadableError) Unwrap() error { return e.Err }
