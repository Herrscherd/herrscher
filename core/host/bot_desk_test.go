package host

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/usagefeed"
	"github.com/Herrscherd/herrscher/core/usage"
)

const (
	botSession   = "revue"
	botGateway   = "chat"
	botAgent     = "rin"
	botToken     = "CHAT_BOT_TOKEN_RIN=secret-value"
	operatorChat = "chat:2"
	guestChat    = "chat:9"
)

func botHub(t *testing.T, withToken bool, sessions ...state.Session) (*hub, *agent.Store) {
	t.Helper()
	store := agent.NewStore(t.TempDir())
	if _, err := store.Create(agent.CreateSpec{Name: botAgent}); err != nil {
		t.Fatalf("create agent: %v", err)
	}
	all := append([]state.Session{{Name: botSession, Agent: botAgent, Gateways: []string{botGateway}}}, sessions...)
	var environ []string
	if withToken {
		environ = []string{botToken}
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	send, _ := sessionLeafOfPath([]string{"session", "send"})
	if err := mountSessionFamily(reg, send); err != nil {
		t.Fatal(err)
	}
	h := testHub(t, hubNeeds{store: authzState(t, all, nil), reg: reg, agents: store, voices: agent.NewDirectory(store, environ, nil, nil), partDir: t.TempDir()})
	return h, store
}

func botInbound() gateway.Inbound {
	return gateway.Inbound{Text: "salut", Conversation: contracts.Conversation{Gateway: botGateway, ID: "c1"}}
}

func asChat(identity string) context.Context {
	return contracts.WithPrincipal(context.Background(), identity)
}

func setBotRule(t *testing.T, store *agent.Store, rule bots.Rule) {
	t.Helper()
	if err := store.SetBotRule(botAgent, botGateway, rule); err != nil {
		t.Fatalf("set rule: %v", err)
	}
}

func botLedger(t *testing.T, store *agent.Store) *bots.Ledger {
	t.Helper()
	ledger, err := store.BotLedger(botAgent, botGateway)
	if err != nil {
		t.Fatalf("ledger: %v", err)
	}
	return ledger
}

func occupy(t *testing.T, store *agent.Store, rule bots.Rule, person string) {
	t.Helper()
	if _, err := botLedger(t, store).Reserve(rule, person); err != nil {
		t.Fatalf("reserve: %v", err)
	}
}

func counted(t *testing.T, store *agent.Store) int {
	t.Helper()
	count, err := botLedger(t, store).Count()
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	return count
}

func TestPausedBotStaysSilentAndCountsNothing(t *testing.T) {
	h, store := botHub(t, true)
	setBotRule(t, store, bots.Rule{Active: false, PerMinute: 5})
	if err := h.Send(asChat(guestChat), botSession, botInbound()); !errors.Is(err, gateway.ErrStaySilent) {
		t.Fatalf("paused bot: err = %v; want silence", err)
	}
	if n := counted(t, store); n != 0 {
		t.Fatalf("paused bot counted %d messages", n)
	}
}

func TestOperatorIsCountedButNeverLimited(t *testing.T) {
	h, store := botHub(t, true)
	if _, err := h.st.LinkIdentities(authz.LocalPersonID, []string{operatorChat}); err != nil {
		t.Fatal(err)
	}
	setBotRule(t, store, bots.Rule{Active: true, PerMinute: 1, Hourly: 1})
	const messages = 3
	for range messages {
		if _, err := h.bots.Admit(asChat(operatorChat), botSession, botGateway); err != nil {
			t.Fatalf("operator held back: %v", err)
		}
	}
	if n := counted(t, store); n != messages {
		t.Fatalf("operator message counted %d times; want %d", n, messages)
	}
}

func TestLinkedPersonIsLimitedPerMinute(t *testing.T) {
	h, store := botHub(t, true)
	linkedGateway(t, h.st, "member")
	rule := bots.Rule{Active: true, PerMinute: 1}
	setBotRule(t, store, rule)
	occupy(t, store, rule, "someone-else")
	if err := h.Send(asChat(linkedChatIdentity), botSession, botInbound()); !errors.Is(err, gateway.ErrStaySilent) {
		t.Fatalf("linked person over the minute limit: err = %v; want silence", err)
	}
}

func TestGuestIsLimitedPerPerson(t *testing.T) {
	h, store := botHub(t, true)
	rule := bots.Rule{Active: true, Hourly: 1}
	setBotRule(t, store, rule)
	occupy(t, store, rule, guestChat)
	if err := h.Send(asChat(guestChat), botSession, botInbound()); !errors.Is(err, gateway.ErrStaySilent) {
		t.Fatalf("guest over the hourly limit: err = %v; want silence", err)
	}
}

func TestFailedSendReleasesTheQuota(t *testing.T) {
	h, store := botHub(t, true)
	linkedGateway(t, h.st, "member")
	setBotRule(t, store, bots.Rule{Active: true, PerMinute: 1})
	for attempt := range 2 {
		if err := h.Send(asChat(linkedChatIdentity), botSession, botInbound()); !errors.Is(err, gateway.ErrNoSession) {
			t.Fatalf("attempt %d: err = %v; want the send to fail with no session, not a limit", attempt, err)
		}
	}
	if n := counted(t, store); n != 0 {
		t.Fatalf("failed sends left %d counted", n)
	}
}

func TestSimultaneousSendsCannotBothPassTheLimit(t *testing.T) {
	h, store := botHub(t, true)
	linkedGateway(t, h.st, "member")
	setBotRule(t, store, bots.Rule{Active: true, PerMinute: 1})
	admitted := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := h.bots.Admit(asChat(linkedChatIdentity), botSession, botGateway)
			admitted <- err
		}()
	}
	silent := 0
	for range 2 {
		if errors.Is(<-admitted, gateway.ErrStaySilent) {
			silent++
		}
	}
	if silent != 1 {
		t.Fatalf("%d messages held back; want exactly one", silent)
	}
}

func TestAgentWithoutItsOwnTokenKeepsTheAccessRefusal(t *testing.T) {
	h, store := botHub(t, false, state.Session{Name: "prive", Person: "sam", Agent: botAgent, Gateways: []string{botGateway}})
	setBotRule(t, store, bots.Rule{Active: false})
	err := h.Send(asChat(guestChat), "prive", botInbound())
	if err == nil || errors.Is(err, gateway.ErrStaySilent) || errors.Is(err, gateway.ErrNoSession) {
		t.Fatalf("no own token: err = %v; want the access refusal kept", err)
	}
}

func TestDailyCapSilencesOnceSpent(t *testing.T) {
	h, store := botHub(t, true)
	linkedGateway(t, h.st, "member")
	setBotRule(t, store, bots.Rule{Active: true, Daily: 1})
	ledger := usagefeed.LedgerIn(h.records.partDir, slog.Default())
	spend := func(cost float64) {
		t.Helper()
		if err := ledger.Append(context.Background(), []usage.Record{{Time: time.Now(), Session: botSession, Cost: cost}}); err != nil {
			t.Fatalf("append: %v", err)
		}
	}
	spend(0.5)
	if err := h.Send(asChat(linkedChatIdentity), botSession, botInbound()); !errors.Is(err, gateway.ErrNoSession) {
		t.Fatalf("under the cap: err = %v; want the send to pass admission", err)
	}
	spend(0.5)
	if err := h.Send(asChat(linkedChatIdentity), botSession, botInbound()); !errors.Is(err, gateway.ErrStaySilent) {
		t.Fatalf("at the cap: err = %v; want silence", err)
	}
}

func guestCreateHub(t *testing.T, vendor string, rule bots.Rule) (*hub, *[]command.Input) {
	t.Helper()
	gateRegistry(t)
	store := agent.NewStore(t.TempDir())
	if _, err := store.Create(agent.CreateSpec{Name: botAgent}); err != nil {
		t.Fatalf("create agent: %v", err)
	}
	setBotRule(t, store, rule)
	var created []command.Input
	leaf := command.Leaf(mustName(t, verbCreate), contracts.EffectWrite, func(_ context.Context, input command.Input) (contracts.Result, error) {
		created = append(created, input)
		return contracts.DataResult("ok"), nil
	}).Help(clitext.CmdParamHealthDeep).ValueParam(paramName, clitext.CmdParamSessionName, true).Access(authz.SessionResource)
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountSessionFamily(reg, leaf); err != nil {
		t.Fatal(err)
	}
	h := testHub(t, hubNeeds{
		store: authzState(t, nil, nil), reg: reg, agents: store, partDir: t.TempDir(),
		voices: agent.NewDirectory(store, []string{botToken}, nil, nil),
		foresee: func(_ context.Context, wish launch.Wish) (launch.Runtime, error) {
			return launch.Runtime{Agent: cmp.Or(wish.Agent, botAgent), Vendor: vendor}, nil
		},
	})
	return h, &created
}

func TestAGuestOpensOnlyASessionThatReads(t *testing.T) {
	reading := bots.Rule{Active: true, Unknown: bots.UnknownRead}
	cases := []struct {
		name   string
		rule   bots.Rule
		vendor string
		agent  string
		opened bool
	}{
		{"a reading bot", reading, "banyan", botAgent, true},
		{"a reading bot of the default agent", reading, "banyan", "", true},
		{"an ignoring bot", bots.Rule{Active: true}, "banyan", botAgent, false},
		{"an ignoring bot of the default agent", bots.Rule{Active: true}, "banyan", "", false},
		{"a reading bot on a backend without a gate", reading, "cypress", botAgent, false},
	}
	for _, tested := range cases {
		t.Run(tested.name, func(t *testing.T) {
			h, created := guestCreateHub(t, tested.vendor, tested.rule)
			_, err := h.Create(asChat(guestChat), gateway.CreateSession{Name: "visite", Agent: tested.agent})
			if tested.opened {
				mustOpenReading(t, err, *created)
				return
			}
			if !errors.Is(err, gateway.ErrStaySilent) || len(*created) != 0 {
				t.Fatalf("creation gave %v and ran %d times, want silence and nothing created", err, len(*created))
			}
		})
	}
}

func mustOpenReading(t *testing.T, err error, created []command.Input) {
	t.Helper()
	if err != nil || len(created) != 1 {
		t.Fatalf("creation gave %v and ran %d times, want one session", err, len(created))
	}
	if mode := created[0].Get(paramApprovals); mode != string(approval.ModePlan) {
		t.Fatalf("the session holds mode %q, want %q", mode, approval.ModePlan)
	}
}
