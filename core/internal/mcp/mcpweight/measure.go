// Package mcpweight measures how many tokens an agent's MCP tool definitions cost, by starting each stdio server of the MCP registry and asking it for its tools.
package mcpweight

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

// DefaultTimeout bounds the whole exchange with one server, from its start to its last answer.
const DefaultTimeout = 15 * time.Second

// DefaultBudget bounds the measure of all the servers of one agent together.
const DefaultBudget = 40 * time.Second

// ReplyMargin is the room kept between the budget and the caller's deadline, for the servers still stopping and for the report to be written.
const ReplyMargin = 10 * time.Second

// StderrTailBytes is how much of a server's stderr a Result keeps, the last bytes the server wrote. The result is raw: a caller masks what it must hide, then cuts it, before showing it.
const StderrTailBytes = 16 << 10

// Concurrency caps how many servers are measured at the same time.
const Concurrency = 4

// MaxPages caps how many tools/list pages one server may return before the measure gives up.
const MaxPages = 100

const (
	maxMessageBytes     = 4 << 20
	maxDefinitionBytes  = 16 << 20
	initialBuffer       = 64 << 10
	stopWaitDelay       = 2 * time.Second
	rpcVersion          = "2.0"
	protocolVersion     = "2025-06-18"
	clientName          = "herrscher-mcp-weight"
	clientVersion       = "1"
	scratchPattern      = "herrscher-mcp-weight-"
	worktreePlaceholder = "{{WORKTREE}}"

	methodInitialize  = "initialize"
	methodInitialized = "notifications/initialized"
	methodToolsList   = "tools/list"
)

// Cause names why a server was not measured, or where its exchange failed.
type Cause string

// The causes a Result carries when the server was not measured, or was measured but did not stop cleanly.
const (
	CauseNotStdio     Cause = "not_stdio"
	CauseNotStarted   Cause = "not_started"
	CauseStart        Cause = "start"
	CauseExited       Cause = "exited"
	CauseTimeout      Cause = "timeout"
	CauseBudget       Cause = "budget"
	CauseCanceled     Cause = "canceled"
	CauseProtocol     Cause = "protocol"
	CauseRejected     Cause = "rejected"
	CauseTooLarge     Cause = "too_large"
	CauseTooManyPages Cause = "too_many_pages"
	CauseStop         Cause = "stop"
	CauseDisabled     Cause = "disabled"
	CauseUnused       Cause = "unused"
)

var (
	errNoTools             = errors.New("tools/list answered without a tools array")
	errPageLimit           = errors.New("tools/list kept returning a next cursor past the page limit")
	errDefinitionsTooLarge = errors.New("tools/list definitions exceed the total size limit")
	errOutputOpen          = errors.New("the server output is still open after the server was killed")
	errBudgetExceeded      = errors.New("the measure budget of all the servers is spent")
)

// Result is the weight of one server's tool definitions, or the reason it has none. Cause is set when the server was not measured, and also when it was measured but did not stop cleanly, in which case Measured stays true. Detail is the Go error text, a machine field for --json only, and Stderr is the raw tail of the server's own stderr, up to StderrTailBytes, which is data from a third party: the caller masks and cuts it before it is shown.
type Result struct {
	Name        string         `json:"name"`
	Transport   string         `json:"transport"`
	Measured    bool           `json:"measured"`
	Tools       int            `json:"tools"`
	Bytes       int            `json:"bytes"`
	Tokens      int            `json:"tokens"`
	ToolInfos   []mcp.ToolInfo `json:"tool_infos,omitempty"`
	Title       string         `json:"title,omitempty"`
	Icon        string         `json:"icon,omitempty"`
	Description string         `json:"description,omitempty"`
	Cause       Cause          `json:"cause,omitempty"`
	Detail      string         `json:"detail,omitempty"`
	Stderr      string         `json:"stderr,omitempty"`
}

type failure struct {
	cause Cause
	err   error
}

func (f *failure) Error() string { return f.err.Error() }

func (f *failure) Unwrap() error { return f.err }

func fail(cause Cause, err error) error {
	return &failure{cause: cause, err: err}
}

// Describe reports a server without starting it: a stdio server is listed as not started, any other transport as not stdio.
func Describe(server mcp.Server) Result {
	result := Result{Name: server.Name, Transport: server.Transport(), Cause: CauseNotStdio}
	if server.Stdio() {
		result.Cause = CauseNotStarted
	}
	return result
}

// Withheld describes a server the agent does not load, Cause saying why: it is disabled or the agent does not use it.
func Withheld(server mcp.Server, cause Cause) Result {
	return Result{Name: server.Name, Transport: server.Transport(), Cause: cause}
}

// Option changes how one server is measured.
type Option func(*settings)

type settings struct {
	inherit    []string
	restricted bool
}

// InheritOnly starts the server with the named variables of the daemon's environment only, plus the variables the server declares.
func InheritOnly(names ...string) Option {
	return func(cfg *settings) {
		cfg.inherit, cfg.restricted = names, true
	}
}

func settingsOf(opts []Option) settings {
	var cfg settings
	for _, opt := range opts {
		opt(&cfg)
	}
	return cfg
}

func (cfg settings) base() []string {
	if !cfg.restricted {
		return gitenv.Environ()
	}
	var env []string
	for _, name := range cfg.inherit {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	return env
}

// Measure starts a stdio server in a scratch directory, lists its tools across every page and reports their count and size. Any other transport is reported as not measured, and a failure is reported with its cause, never dropped.
func Measure(ctx context.Context, server mcp.Server, timeout time.Duration, opts ...Option) Result {
	if !server.Stdio() {
		return Describe(server)
	}
	result := Result{Name: server.Name, Transport: server.Transport()}
	outcome := serve(ctx, server, timeout, settingsOf(opts))
	if outcome.err != nil {
		result.Cause = causeOf(outcome.err)
		result.Detail = outcome.err.Error()
		result.Stderr = outcome.stderr
		return result
	}
	fillWeight(&result, outcome.tools)
	result.Title = titleOf(outcome.info, server.Name)
	result.Icon = iconOf(outcome.info.Icons)
	result.Description = outcome.info.Description
	if outcome.stop != nil {
		result.Cause = CauseStop
		result.Detail = outcome.stop.Error()
		result.Stderr = outcome.stderr
	}
	return result
}

// Measurer measures servers under one slot pool shared by all its calls, so that reports asked at the same time never run more than Concurrency servers together.
type Measurer struct {
	slots chan struct{}
	opts  []Option
}

// NewMeasurer returns a Measurer that keeps at most Concurrency stdio servers running at a time, and starts each of them with opts.
func NewMeasurer(opts ...Option) *Measurer {
	return &Measurer{slots: make(chan struct{}, Concurrency), opts: opts}
}

// Probe measures one server under the measurer's slots and options, as MeasureAll does.
func (m *Measurer) Probe(ctx context.Context, server mcp.Server) Result {
	return m.measureInTurn(ctx, server)
}

// MeasureAll measures the servers within one budget, each stdio server only once it holds one of the measurer's slots, and the results keep the order of the servers given. A server the budget or the caller cuts short while it waits for a slot is reported with its cause, and every server gets a Result.
func (m *Measurer) MeasureAll(ctx context.Context, servers []mcp.Server, budget time.Duration) []Result {
	budgetCtx, cancel := context.WithTimeoutCause(ctx, budget, errBudgetExceeded)
	defer cancel()
	results := make([]Result, len(servers))
	var measures sync.WaitGroup
	for index, server := range servers {
		measures.Go(func() {
			results[index] = m.measureInTurn(budgetCtx, server)
		})
	}
	measures.Wait()
	return results
}

func (m *Measurer) measureInTurn(ctx context.Context, server mcp.Server) Result {
	if !server.Stdio() {
		return Describe(server)
	}
	if err := m.acquire(ctx); err != nil {
		return Result{Name: server.Name, Transport: server.Transport(), Cause: causeOf(err), Detail: err.Error()}
	}
	defer m.release()
	return Measure(ctx, server, DefaultTimeout, m.opts...)
}

func (m *Measurer) acquire(ctx context.Context) error {
	select {
	case m.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return contextFailure(ctx)
	}
}

func (m *Measurer) release() {
	<-m.slots
}

func fillWeight(result *Result, tools []json.RawMessage) {
	var definitions strings.Builder
	definitions.Grow(totalBytes(tools))
	infos := make([]mcp.ToolInfo, 0, len(tools))
	for _, tool := range tools {
		definitions.Write(tool)
		if info, ok := toolInfoOf(tool); ok {
			infos = append(infos, info)
		}
	}
	result.Measured = true
	result.ToolInfos = infos
	result.Tools = len(tools)
	result.Bytes = definitions.Len()
	result.Tokens = contextwindow.EstimateTokens(definitions.String())
}

func causeOf(err error) Cause {
	if broken, ok := errors.AsType[*failure](err); ok {
		return broken.cause
	}
	return CauseProtocol
}

type outcome struct {
	tools  []json.RawMessage
	info   serverInfo
	stderr string
	err    error
	stop   error
}

func serve(ctx context.Context, server mcp.Server, timeout time.Duration, cfg settings) outcome {
	dir, err := os.MkdirTemp("", scratchPattern)
	if err != nil {
		return outcome{err: fail(CauseStart, err)}
	}
	defer removeScratch(dir)
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	session, err := start(runCtx, server, dir, cfg)
	if err != nil {
		return outcome{err: startFailure(runCtx, err)}
	}
	served, listErr := listTools(runCtx, session)
	cancel()
	stopErr := session.stop()
	return outcome{tools: served.tools, info: served.info, stderr: session.stderrTail(), err: listErr, stop: stopErr}
}

func startFailure(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return contextFailure(ctx)
	}
	return err
}

func removeScratch(dir string) {
	if err := os.RemoveAll(dir); err != nil {
		slog.Warn("mcp weight: scratch directory not removed", "path", dir, "err", err)
	}
}

func substitute(value, dir string) string {
	return strings.ReplaceAll(value, worktreePlaceholder, dir)
}

func environment(base []string, extra map[string]string, dir string) []string {
	env := append([]string(nil), base...)
	for _, name := range slices.Sorted(maps.Keys(extra)) {
		env = append(env, name+"="+substitute(extra[name], dir))
	}
	return env
}
