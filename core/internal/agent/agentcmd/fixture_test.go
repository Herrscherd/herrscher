package agentcmd_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/agentcmd"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	rin = "rin"

	runningGateway = "chat"
	stoppedGateway = "other"

	cedarModel = "gw-cedar-1"

	pendingApprovals = 2
	knownHost        = "vps-1"

	testBotWait = 50 * time.Millisecond
)

var (
	errUnknownModel = errors.New("unknown model")
	errNoConnector  = errors.New("no connector")
)

type desk struct {
	reg      *cli.Registry
	root     string
	store    *agent.Store
	voices   *agent.Directory
	tokens   *memoryTokens
	sessions map[string][]string
	reviewed []string
	memories map[string]int
	drafter  *fakeDrafter
	lang     i18n.Language
	plugin   func(ctx context.Context, args []string) (contracts.Result, error)
	platform gateway.BotDesk
	held     *agentcmd.BotCredential
	session  string

	mappings     map[string]authz.Role
	mappingsErr  error
	approvers    []authz.Approver
	approversErr error
	triggers     map[string]string
}

type fakeDrafter struct {
	answer  string
	err     error
	prompts []string
}

func (f *fakeDrafter) Draft(_ context.Context, prompt string) (string, error) {
	f.prompts = append(f.prompts, prompt)
	return f.answer, f.err
}

func newDesk(t *testing.T, tokenHolders ...string) *desk {
	t.Helper()
	root := filepath.Join(t.TempDir(), "agents")
	store := agent.NewStore(root)
	environ := make([]string, 0, len(tokenHolders))
	for _, gateway := range tokenHolders {
		environ = append(environ, agent.BotTokenKey(gateway, rin)+"=token")
	}
	opened := &desk{
		reg:      cli.NewRegistry(clitext.NewMessages()),
		root:     root,
		store:    store,
		sessions: make(map[string][]string),
		drafter:  &fakeDrafter{},
		lang:     i18n.English,
	}
	opened.voices = agent.NewDirectory(store, environ, slog.New(slog.DiscardHandler), opened.runningSession)
	opened.tokens = &memoryTokens{values: make(map[string]string)}
	for _, entry := range environ {
		key, value, _ := strings.Cut(entry, "=")
		opened.tokens.values[key] = value
	}
	err := agentcmd.Mount(opened.reg, agentcmd.Needs{
		Messages:       clitext.NewMessages(),
		Language:       func() i18n.Language { return opened.lang },
		Plugin:         opened.invoke,
		BotPending:     func(string, string) int { return pendingApprovals },
		Soul:           opened.drafter,
		BotWait:        testBotWait,
		RunningSession: opened.runningSession,
		BotMappings: func() (map[string]authz.Role, error) {
			return opened.mappings, opened.mappingsErr
		},
		BotApprovers: func() ([]authz.Approver, error) {
			return opened.approvers, opened.approversErr
		},
		BotDesk: func(string) (gateway.BotDesk, bool) {
			return opened.platform, opened.platform != nil
		},
		BotCredential: func(context.Context, string, string) (agentcmd.BotCredential, bool) {
			if opened.held == nil {
				return agentcmd.BotCredential{}, false
			}
			return *opened.held, true
		},
		Memories: func(_ context.Context, name string) (int, bool) {
			count, known := opened.memories[name]
			return count, known
		},
		Agents: agent.NewRoster(agent.RosterNeeds{
			Store:               store,
			Voices:              opened.voices,
			Tokens:              opened.tokens,
			Gateways:            func() []string { return []string{runningGateway} },
			KnowsHost:           func(host string) bool { return host == knownHost },
			FallbackVendor:      vendorOf,
			SessionsOf:          func(name string) []string { return opened.sessions[name] },
			PullRequestAgentsOf: func() []string { return opened.reviewed },
			IssueAgents:         func() (map[string]string, error) { return opened.triggers, nil },
			SoulSessionsOf:      func(context.Context, string, string) []agent.SoulSession { return nil },
			Log:                 slog.New(slog.DiscardHandler),
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return opened
}

func (d *desk) runningSession(string, string) (string, bool) {
	return d.session, d.session != ""
}

func deskWithRin(t *testing.T, tokenHolders ...string) *desk {
	t.Helper()
	opened := newDesk(t, tokenHolders...)
	opened.must(t, "agent", "create", "--name", rin, "--soul", "persona")
	return opened
}

func vendorOf(modelID string) (string, error) {
	if modelID == cedarModel {
		return "cedar", nil
	}
	return "", errUnknownModel
}

func (d *desk) invoke(ctx context.Context, args []string) (contracts.Result, error) {
	if d.plugin == nil {
		return contracts.Result{}, errNoConnector
	}
	return d.plugin(ctx, args)
}

func (d *desk) run(t *testing.T, argv ...string) (string, error) {
	t.Helper()
	result, err := d.reg.Dispatch(contracts.WithPrincipal(t.Context(), authz.LocalPrincipal), argv)
	if err != nil {
		return "", err
	}
	return cli.Render(clitext.NewMessages(), result, nil, d.reg.WantsJSON(argv), d.lang)
}

func (d *desk) must(t *testing.T, argv ...string) string {
	t.Helper()
	text, err := d.run(t, argv...)
	if err != nil {
		t.Fatalf("%v: %v", argv, err)
	}
	return text
}

func (d *desk) refused(t *testing.T, argv ...string) error {
	t.Helper()
	text, err := d.run(t, argv...)
	if err == nil {
		t.Fatalf("%v = %q, want a refusal", argv, text)
	}
	return err
}

func (d *desk) set(t *testing.T, field, value string) {
	t.Helper()
	d.must(t, "agent", "set-"+field, "--name", rin, "--value", value)
}

func (d *desk) refusesToSet(t *testing.T, field, value string) error {
	t.Helper()
	return d.refused(t, "agent", "set-"+field, "--name", rin, "--value", value)
}

func (d *desk) has(name string) bool {
	_, found := d.store.Get(name)
	return found
}

type shownProfile struct {
	Name            string          `json:"name"`
	Backend         string          `json:"backend"`
	Soul            string          `json:"soul"`
	SoulError       string          `json:"soul_error"`
	Description     string          `json:"description"`
	Color           string          `json:"color"`
	Avatar          string          `json:"avatar"`
	Language        string          `json:"language"`
	Model           string          `json:"model"`
	Host            string          `json:"host"`
	Account         string          `json:"account"`
	AccountFallback string          `json:"accountFallback"`
	FallbackVendor  string          `json:"fallbackVendor"`
	FallbackModel   string          `json:"fallbackModel"`
	SessionCost     float64         `json:"sessionCostBudget"`
	Default         bool            `json:"default"`
	DefaultReviewer bool            `json:"defaultReviewer"`
	Tags            []string        `json:"tags"`
	Reply           string          `json:"reply"`
	Channels        []string        `json:"channels"`
	Tokens          map[string]bool `json:"tokens"`
	ContextDelta    string          `json:"contextDelta"`
	StablePrefix    string          `json:"stablePrefix"`
	CreatedAt       string          `json:"createdAt"`
	SessionCount    int             `json:"sessionCount"`
	Reviews         []string        `json:"reviews"`
	MemoryCount     *int            `json:"memoryCount"`
	MemoryBudget    struct {
		RecallTokens int `json:"recallTokens"`
	} `json:"memoryBudget"`
	SkillsBudget struct {
		MenuTokens      int `json:"menuTokens"`
		ExpansionTokens int `json:"expansionTokens"`
	} `json:"skillsBudget"`
}

func (d *desk) shown(t *testing.T, name string) shownProfile {
	t.Helper()
	return decoded[shownProfile](t, d.must(t, "agent", "show", "--name", name, "--json"))
}

func (d *desk) listed(t *testing.T) []shownProfile {
	t.Helper()
	return decoded[[]shownProfile](t, d.must(t, "agent", "list", "--json"))
}

func decoded[T any](t *testing.T, text string) T {
	t.Helper()
	var value T
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatalf("%q is not the wanted JSON: %v", text, err)
	}
	return value
}

func requireMention(t *testing.T, err error, param string) {
	t.Helper()
	if !strings.Contains(err.Error(), param) {
		t.Fatalf("err = %v, want it to name %s", err, param)
	}
}

func requireKey(t *testing.T, err error, want localized.Key) {
	t.Helper()
	keyed, found := errors.AsType[interface {
		error
		Key() localized.Key
	}](err)
	if !found || keyed.Key() != want {
		t.Fatalf("err = %v, want the text %s", err, want)
	}
}

func requireCode(t *testing.T, err error, want contracts.Code) {
	t.Helper()
	noticed, found := errors.AsType[contracts.NoticeError](err)
	if !found || noticed.Notice().Code != want {
		t.Fatalf("err = %v, want the notice %s", err, want.Key())
	}
}
