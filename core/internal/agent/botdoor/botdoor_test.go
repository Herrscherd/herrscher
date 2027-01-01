package botdoor

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

const (
	botAgent   = "rin"
	botGateway = "chat"
	botSession = "review"
	writer     = "chat:9"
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
	})
}

func fromWriter(t *testing.T) context.Context {
	t.Helper()
	return authz.WithPrincipal(t.Context(), authz.Principal{ID: writer})
}

func TestTheDoorCountsOnlyTheMessagesABotAnswers(t *testing.T) {
	open := bots.Rule{Active: true}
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
		{"a rule that cannot be read", street{rule: open, ruleErr: errUnread}, true, 0},
		{"a guest kept out of the session", street{rule: open, guest: true}, true, 0},
		{"a guest invited in the session", street{rule: open, guest: true, invited: true}, false, 1},
		{"a daily cap reached", street{rule: bots.Rule{Active: true, Daily: 1}, spent: 1}, true, 0},
		{"a daily cap not reached", street{rule: bots.Rule{Active: true, Daily: 1}, spent: 0.5}, false, 1},
		{"a daily cost that cannot be read", street{rule: bots.Rule{Active: true, Daily: 1}, spent: 1, spentErr: errUnread}, false, 1},
		{"the operator past the daily cap", street{rule: bots.Rule{Active: true, Daily: 1}, spent: 1, isOperator: true}, false, 1},
	}
	for index := range cases {
		tested := &cases[index]
		t.Run(tested.name, func(t *testing.T) {
			door := tested.street.door(t)
			_, err := door.Admit(fromWriter(t), botSession, botGateway)
			if silent := errors.Is(err, gateway.ErrStaySilent); silent != tested.silent || (err != nil && !silent) {
				t.Fatalf("admission gave %v, want silence %v", err, tested.silent)
			}
			tested.street.requireCount(t, tested.counted)
		})
	}
}

func (s *street) requireCount(t *testing.T, want int) {
	t.Helper()
	count, err := s.ledger.Count()
	if err != nil || count != want {
		t.Fatalf("the ledger counts %d messages, %v, want %d", count, err, want)
	}
}

func TestAnUnknownGuestStatusIsToldInsteadOfSilence(t *testing.T) {
	place := street{rule: bots.Rule{Active: true}, guestErr: errUnread}
	if _, err := place.door(t).Admit(fromWriter(t), botSession, botGateway); !errors.Is(err, errUnread) {
		t.Fatalf("admission gave %v, want the read failure", err)
	}
}

func TestAMessageWithoutAGatewayOrWithoutADoorIsLetIn(t *testing.T) {
	place := street{}
	if _, err := place.door(t).Admit(fromWriter(t), botSession, ""); err != nil {
		t.Fatalf("a message without a gateway gave %v", err)
	}
	var none *Door
	if _, err := none.Admit(fromWriter(t), botSession, botGateway); err != nil {
		t.Fatalf("a message without a door gave %v", err)
	}
}

func TestGivingAMessageBackUncountsItAndKeepsTheCause(t *testing.T) {
	place := street{rule: bots.Rule{Active: true}}
	reservation, err := place.door(t).Admit(fromWriter(t), botSession, botGateway)
	if err != nil {
		t.Fatal(err)
	}
	if cause := GiveBack(reservation, errUnread); !errors.Is(cause, errUnread) {
		t.Fatalf("giving back gave %v, want the cause", cause)
	}
	place.requireCount(t, 0)
}
