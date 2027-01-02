package mcpcmd_test

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcalls"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcmd"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	knownAgent  = "builder"
	knownSecret = "known-secret-406-value"
	masked      = "***"
	importLimit = 1 << 20
	changeLimit = 30 * time.Second
)

var (
	errUnknownAgent   = errors.New("no such agent")
	errUnknownSession = errors.New("no such session")
)

type args map[string]string

type probe func(ctx context.Context, server mcp.Server) mcpweight.Result

func answering(stderr string, measured bool) probe {
	return func(context.Context, mcp.Server) mcpweight.Result {
		if measured {
			return mcpweight.Result{Name: "docs", Transport: mcp.TransportStdio, Measured: true}
		}
		return mcpweight.Result{Name: "docs", Transport: mcp.TransportStdio, Cause: mcpweight.CauseExited, Stderr: stderr}
	}
}

type scriptedMeasurer struct {
	probe    probe
	results  []mcpweight.Result
	measured []mcp.Server
}

func (m *scriptedMeasurer) Probe(ctx context.Context, server mcp.Server) mcpweight.Result {
	return m.probe(ctx, server)
}

func (m *scriptedMeasurer) MeasureAll(_ context.Context, servers []mcp.Server, _ time.Duration) []mcpweight.Result {
	m.measured = append(m.measured, servers...)
	return m.results
}

type oneAgent struct {
	selection *mcpregistry.Selection
}

func (oneAgent) Known(name string) error {
	if name != knownAgent {
		return errUnknownAgent
	}
	return nil
}

func (a oneAgent) SelectMCP(_, _ string, declared []mcp.Server) (mcpregistry.Selection, error) {
	if a.selection != nil {
		return *a.selection, nil
	}
	var selection mcpregistry.Selection
	for index := range declared {
		if !declared[index].Disabled && !declared[index].Unused {
			selection.Servers = append(selection.Servers, declared[index].Name)
		}
	}
	return selection, nil
}

type storedSessions struct {
	store     *state.State
	refusal   error
	strangers bool
	changes   int
	signedIn  []string
}

func (s *storedSessions) Known(session string) error {
	if _, ok := s.store.FindSession(session); !ok {
		return errUnknownSession
	}
	return nil
}

func (s *storedSessions) Person(session string) (string, bool) {
	found, ok := s.store.FindSession(session)
	return found.Person, ok
}

func (s *storedSessions) HoldsToken(context.Context, string) bool { return !s.strangers }

func (s *storedSessions) ChangeMCPUse(_ context.Context, change func() error) error {
	s.changes++
	if err := change(); err != nil {
		return err
	}
	return s.refusal
}

func (s *storedSessions) SignedIn(person string) { s.signedIn = append(s.signedIn, person) }

type setup struct {
	probe      probe
	results    []mcpweight.Result
	selection  *mcpregistry.Selection
	refusal    error
	strangers  bool
	store      *state.State
	keeper     *mcpregistry.Keeper
	links      io.Writer
	lang       i18n.Language
	home       string
	engines    []declaration.MCPEngine
	providers  func(context.Context, func(string) (string, bool)) []mcpcmd.ProviderLook
	calls      []mcpcalls.Call
	unreadable []string
	hidden     string
	now        time.Time
}

type desk struct {
	store     *state.State
	statePath string
	home      string
	vaultDir  string
	lang      i18n.Language
	sessions  *storedSessions
	measurer  *scriptedMeasurer
	registry  *cli.Registry
}

func newDesk(t *testing.T, given setup) *desk {
	t.Helper()
	if given.keeper == nil {
		keyring.MockInit()
		given.keeper = mcpregistry.NewKeeper(filepath.Join(t.TempDir(), "vault"))
	}
	if given.now.IsZero() {
		given.now = time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	}
	opened := &desk{
		store:     given.store,
		statePath: filepath.Join(t.TempDir(), "state.json"),
		home:      homeOf(t, given.home),
		vaultDir:  given.keeper.Dir,
		lang:      i18n.Resolve(given.lang),
		measurer:  &scriptedMeasurer{probe: given.probe, results: given.results},
	}
	if opened.store == nil {
		opened.store = state.NewState(opened.statePath)
	}
	opened.sessions = &storedSessions{store: opened.store, refusal: given.refusal, strangers: given.strangers}
	opened.registry = opened.mount(t, given)
	return opened
}

func (d *desk) mount(t *testing.T, given setup) *cli.Registry {
	t.Helper()
	if given.links == nil {
		given.links = io.Discard
	}
	servers := mcpregistry.New(mcpregistry.Needs{
		Store:       d.store,
		Keeper:      given.keeper,
		Measurer:    d.measurer,
		Agents:      oneAgent{selection: given.selection},
		Sessions:    d.sessions,
		Tracked:     agent.IsTrackedFile,
		LocalPerson: authz.LocalPersonID,
	})
	messages := clitext.NewMessages()
	node, err := mcpcmd.Family(mcpcmd.Needs{
		Registry:    servers,
		Messages:    messages,
		Lang:        func() i18n.Language { return d.lang },
		ChangeLimit: changeLimit,
		Links:       given.links,
		Home:        func() (string, error) { return d.home, nil },
		Engines:     func() []declaration.MCPEngine { return given.engines },
		Providers:   given.providers,
		Calls: func(since, now time.Time) ([]mcpcalls.Call, []string, error) {
			return given.calls, given.unreadable, nil
		},
		Visible: func(_ context.Context, agent string) bool { return agent != given.hidden },
		Clock:   func() time.Time { return given.now },
	})
	if err != nil {
		t.Fatal(err)
	}
	registry := cli.NewRegistry(messages)
	if err := registry.MountNative(node); err != nil {
		t.Fatal(err)
	}
	return registry
}

func (d *desk) run(t *testing.T, verb string, given args) (string, error) {
	t.Helper()
	return d.answer(t, verb, given, false)
}

func (d *desk) runJSON(t *testing.T, verb string, given args) (string, error) {
	t.Helper()
	return d.answer(t, verb, given, true)
}

func (d *desk) answer(t *testing.T, verb string, given args, asJSON bool) (string, error) {
	t.Helper()
	line := []string{mcpcmd.FamilyName, verb}
	for name, value := range given {
		line = append(line, "--"+name+"="+value)
	}
	result, err := d.registry.Dispatch(t.Context(), line)
	if err != nil {
		return "", err
	}
	return cli.Render(clitext.NewMessages(), result, nil, asJSON, d.lang)
}

func (d *desk) addDocs(t *testing.T) {
	t.Helper()
	if _, err := d.run(t, "add", args{"name": "docs", "command": "docs-mcp"}); err != nil {
		t.Fatal(err)
	}
}

func (d *desk) addDocsWith(t *testing.T, secret string) {
	t.Helper()
	if _, err := d.run(t, "add", args{"name": "docs", "command": "docs-bin", "env": `{"TOKEN":"` + secret + `"}`}); err != nil {
		t.Fatal(err)
	}
}

func (d *desk) secretOf(t *testing.T, server, key string) string {
	t.Helper()
	opened, err := vault.Open(t.Context(), d.vaultDir)
	if err != nil {
		t.Fatal(err)
	}
	value, err := opened.Value(mcp.VaultNameOfEnv(server, key))
	if errors.Is(err, vault.ErrNotFound) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func homeOf(t *testing.T, home string) string {
	t.Helper()
	if home != "" {
		return home
	}
	return t.TempDir()
}
