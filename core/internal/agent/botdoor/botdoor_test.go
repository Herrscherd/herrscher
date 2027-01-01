package botdoor

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

const (
	botAgent   = "rin"
	botGateway = "chat"
	botSession = "review"
	writer     = "chat:9"
	unnamed    = "9"
)

var errUnread = errors.New("the file cannot be read")

type street struct {
	rule       bots.Rule
	ruleErr    error
	ledger     *bots.Ledger
	voiceless  bool
	elsewhere  bool
	agentless  bool
	guest      bool
	guestErr   error
	invited    bool
	isOperator bool
	spent      float64
	spentErr   error
	readOnly   bool
	ungated    bool
	opensErr   error
	hidden     bool
}

func (s *street) BotRule(string, string) (bots.Rule, error) { return s.rule, s.ruleErr }

func (s *street) BotLedger(string, string) (*bots.Ledger, error) { return s.ledger, nil }

func (s *street) HasToken(gatewayKind, agentName string) bool {
	return !s.voiceless && gatewayKind == botGateway && agentName == botAgent
}

func (s *street) Identified(principal authz.Principal) authz.Principal { return principal }

func (s *street) Guest(authz.Principal) (bool, error) { return s.guest, s.guestErr }

func (s *street) GuestMayReach(string) bool { return s.invited }

func (s *street) agentOf(string) string {
	if s.agentless {
		return ""
	}
	return botAgent
}

func (s *street) opens(_ context.Context, asked string) (Opening, error) {
	if s.agentless {
		return Opening{}, s.opensErr
	}
	return Opening{Agent: cmp.Or(asked, botAgent), HoldsReading: !s.ungated}, s.opensErr
}

func (s *street) door(t *testing.T) *Door {
	t.Helper()
	s.ledger = bots.NewLedger(filepath.Join(t.TempDir(), "ledger.json"), time.Now)
	return New(Needs{
		Rules:      s,
		Voices:     s,
		People:     func() People { return s },
		FromChat:   func(context.Context) bool { return !s.elsewhere },
		AgentOf:    s.agentOf,
		IsOperator: func(string) bool { return s.isOperator },
		SpentToday: func(string, string) (float64, error) { return s.spent, s.spentErr },
		ReadsOnly:  func(string) bool { return s.readOnly },
		Opens:      s.opens,
		Visible:    func(string, authz.Principal) bool { return !s.hidden },
	})
}

func fromAuthor(t *testing.T, identity string) context.Context {
	t.Helper()
	return authz.WithPrincipal(t.Context(), authz.Principal{ID: identity})
}

func (s *street) requireCount(t *testing.T, want int) {
	t.Helper()
	count, err := s.ledger.Count()
	if err != nil || count != want {
		t.Fatalf("the ledger counts %d messages, %v, want %d", count, err, want)
	}
}

func TestTheDoorCountsOnlyTheMessagesABotAnswers(t *testing.T) {
	open := bots.Rule{Active: true}
	reading := bots.Rule{Active: true, Unknown: bots.UnknownRead}
	cases := []struct {
		name    string
		street  street
		silent  bool
		counted int
	}{
		{"an active bot", street{rule: open}, false, 1},
		{"a paused bot", street{}, true, 0},
		{"a message from elsewhere than a chat", street{elsewhere: true}, false, 0},
		{"a session without an agent", street{agentless: true}, false, 0},
		{"an agent without a bot of its own", street{voiceless: true}, false, 0},
		{"a hidden agent without a bot of its own", street{voiceless: true, hidden: true}, true, 0},
		{"a rule that cannot be read", street{rule: open, ruleErr: errUnread}, true, 0},
		{"a linked person", street{rule: open}, false, 1},
		{"the operator past the daily cap", street{rule: bots.Rule{Active: true, Daily: 1}, spent: 1, isOperator: true}, false, 1},
		{"a guest kept out by the default ignore", street{rule: open, guest: true, invited: true, readOnly: true}, true, 0},
		{"a guest in a read-only session", street{rule: reading, guest: true, invited: true, readOnly: true}, false, 1},
		{"a guest in a session that writes", street{rule: reading, guest: true, invited: true}, true, 0},
		{"a guest kept out of the session", street{rule: reading, guest: true, readOnly: true}, true, 0},
		{"a guest with a read rule and no gated backend", street{rule: reading, guest: true, invited: true}, true, 0},
		{"a daily cap reached", street{rule: bots.Rule{Active: true, Daily: 1}, spent: 1}, true, 0},
		{"a daily cap not reached", street{rule: bots.Rule{Active: true, Daily: 1}, spent: 0.5}, false, 1},
		{"a daily cost that cannot be read", street{rule: bots.Rule{Active: true, Daily: 1}, spent: 1, spentErr: errUnread}, false, 1},
	}
	for index := range cases {
		tested := &cases[index]
		t.Run(tested.name, func(t *testing.T) {
			door := tested.street.door(t)
			_, err := door.Admit(fromAuthor(t, writer), botSession, botGateway)
			if silent := errors.Is(err, gateway.ErrStaySilent); silent != tested.silent || (err != nil && !silent) {
				t.Fatalf("admission gave %v, want silence %v", err, tested.silent)
			}
			tested.street.requireCount(t, tested.counted)
		})
	}
}

func TestPermitsSilencesWhatAdmissionSilences(t *testing.T) {
	reading := bots.Rule{Active: true, Unknown: bots.UnknownRead}
	cases := []struct {
		name   string
		street street
		silent bool
	}{
		{"a linked person", street{rule: reading}, false},
		{"a guest in a read-only session", street{rule: reading, guest: true, invited: true, readOnly: true}, false},
		{"a guest in a session that writes", street{rule: reading, guest: true, invited: true}, true},
		{"a guest under ignore", street{rule: bots.Rule{Active: true}, guest: true, invited: true, readOnly: true}, true},
		{"a person the agent is hidden from", street{rule: reading, hidden: true}, true},
	}
	for index := range cases {
		tested := &cases[index]
		t.Run(tested.name, func(t *testing.T) {
			err := tested.street.door(t).Permits(fromAuthor(t, writer), botSession, botGateway)
			if silent := errors.Is(err, gateway.ErrStaySilent); silent != tested.silent || (err != nil && !silent) {
				t.Fatalf("permission gave %v, want silence %v", err, tested.silent)
			}
			tested.street.requireCount(t, 0)
		})
	}
}

func TestAGuestOpensASessionOnlyThroughAReadingBot(t *testing.T) {
	reading := bots.Rule{Active: true, Unknown: bots.UnknownRead}
	cases := []struct {
		name   string
		street street
		author string
		agent  string
		reads  bool
		silent bool
	}{
		{"a read bot opens a session that reads", street{rule: reading, guest: true}, writer, botAgent, true, false},
		{"the default agent passes the same door", street{rule: reading, guest: true}, writer, "", true, false},
		{"an ignoring bot opens nothing", street{rule: bots.Rule{Active: true}, guest: true}, writer, botAgent, false, true},
		{"an ignoring default agent opens nothing", street{rule: bots.Rule{Active: true}, guest: true}, writer, "", false, true},
		{"a paused read bot opens nothing", street{rule: bots.Rule{Unknown: bots.UnknownRead}, guest: true}, writer, botAgent, false, true},
		{"a read bot whose backend cannot be held opens nothing", street{rule: reading, guest: true, ungated: true}, writer, botAgent, false, true},
		{"a runtime that cannot be known opens nothing", street{rule: reading, guest: true, opensErr: errUnread}, writer, botAgent, false, true},
		{"a guest from an unnamed identity opens nothing", street{rule: reading, guest: true}, unnamed, botAgent, false, true},
		{"a linked person is not a guest", street{rule: bots.Rule{Active: true}}, writer, botAgent, false, false},
		{"an agent without its own bot is unchanged", street{rule: reading, guest: true, voiceless: true}, writer, botAgent, false, false},
		{"a session without an agent is unchanged", street{guest: true, agentless: true}, writer, "", false, false},
	}
	for index := range cases {
		tested := &cases[index]
		t.Run(tested.name, func(t *testing.T) {
			reads, err := tested.street.door(t).Creation(fromAuthor(t, tested.author), tested.agent)
			if silent := errors.Is(err, gateway.ErrStaySilent); silent != tested.silent || (err != nil && !silent) {
				t.Fatalf("creation gave %v, want silence %v", err, tested.silent)
			}
			if reads != tested.reads {
				t.Fatalf("creation held to reading = %v, want %v", reads, tested.reads)
			}
		})
	}
}

func TestAnUnknownGuestStatusIsToldInsteadOfSilence(t *testing.T) {
	place := street{rule: bots.Rule{Active: true}, guestErr: errUnread}
	if _, err := place.door(t).Admit(fromAuthor(t, writer), botSession, botGateway); !errors.Is(err, errUnread) {
		t.Fatalf("admission gave %v, want the read failure", err)
	}
}

func TestAMessageWithoutAGatewayOrWithoutADoorIsLetIn(t *testing.T) {
	place := street{}
	if _, err := place.door(t).Admit(fromAuthor(t, writer), botSession, ""); err != nil {
		t.Fatalf("a message without a gateway gave %v", err)
	}
	var none *Door
	if _, err := none.Admit(fromAuthor(t, writer), botSession, botGateway); err != nil {
		t.Fatalf("a message without a door gave %v", err)
	}
}

func TestGivingAMessageBackUncountsItAndKeepsTheCause(t *testing.T) {
	place := street{rule: bots.Rule{Active: true}}
	reservation, err := place.door(t).Admit(fromAuthor(t, writer), botSession, botGateway)
	if err != nil {
		t.Fatal(err)
	}
	if cause := GiveBack(reservation, errUnread); !errors.Is(cause, errUnread) {
		t.Fatalf("giving back gave %v, want the cause", cause)
	}
	place.requireCount(t, 0)
}

func TestACreationOfAHiddenAgentStaysSilent(t *testing.T) {
	s := &street{rule: bots.Rule{Active: true, Unknown: bots.UnknownRead}, hidden: true}
	_, err := s.door(t).Creation(fromAuthor(t, writer), botAgent)
	if !errors.Is(err, gateway.ErrStaySilent) {
		t.Fatalf("creation gave %v, want silence", err)
	}
}

func TestACreationRefusedByVisibilityStaysSilentForAKnownPerson(t *testing.T) {
	s := &street{rule: bots.Rule{Active: true, Unknown: bots.UnknownRead}, opensErr: &agent.VisibilityRefusedError{Agent: botAgent}}
	_, err := s.door(t).Creation(fromAuthor(t, writer), botAgent)
	if !errors.Is(err, gateway.ErrStaySilent) {
		t.Fatalf("creation refused by visibility gave %v, want silence", err)
	}
}
