package agent

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	botRulePrefix   = "bot-"
	botRuleSuffix   = ".json"
	botLedgerSuffix = ".messages.json"
)

func botRuleFile(gateway string) string { return botRulePrefix + gateway + botRuleSuffix }

func botLedgerFile(gateway string) string { return botRulePrefix + gateway + botLedgerSuffix }

// BotRule reads how an agent answers on a gateway. A missing rule file means [bots.DefaultRule].
func (s *Store) BotRule(name, gateway string) (bots.Rule, error) {
	home, err := s.botHome(name, gateway)
	if err != nil {
		return bots.Rule{}, err
	}
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(home, botRuleFile(gateway))))
	if errors.Is(err, fs.ErrNotExist) {
		return bots.DefaultRule(), nil
	}
	if err != nil {
		return bots.Rule{}, fmt.Errorf("read bot rule of %q on %q: %w", name, gateway, err)
	}
	return bots.Decode(raw)
}

// SetBotRule writes how an agent answers on a gateway, in one piece.
func (s *Store) SetBotRule(name, gateway string, rule bots.Rule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	home, err := s.botHome(name, gateway)
	if err != nil {
		return err
	}
	text, err := rule.Encode()
	if err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(home, botRuleFile(gateway)), text, fileMode)
}

// BotLedger returns the ledger of messages an agent accepted on a gateway. The same ledger is returned for the same agent and gateway, so that its limits hold across calls.
func (s *Store) BotLedger(name, gateway string) (*bots.Ledger, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	home, err := s.botHome(name, gateway)
	if err != nil {
		return nil, err
	}
	key := home + "\x00" + gateway
	if ledger, held := s.ledgers[key]; held {
		return ledger, nil
	}
	if s.ledgers == nil {
		s.ledgers = make(map[string]*bots.Ledger)
	}
	ledger := bots.NewLedger(filepath.Join(home, botLedgerFile(gateway)), time.Now)
	s.ledgers[key] = ledger
	return ledger, nil
}

// BotGateways lists the gateways on which an agent keeps a rule file.
func (s *Store) BotGateways(name string) ([]string, error) {
	home, err := s.home(name)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(home)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list bot rules of %q: %w", name, err)
	}
	var gateways []string
	for _, entry := range entries {
		if gateway, found := botGatewayOf(entry.Name()); found {
			gateways = append(gateways, gateway)
		}
	}
	return gateways, nil
}

func botGatewayOf(file string) (string, bool) {
	if strings.HasSuffix(file, botLedgerSuffix) {
		return "", false
	}
	withoutPrefix, found := strings.CutPrefix(file, botRulePrefix)
	if !found {
		return "", false
	}
	return strings.CutSuffix(withoutPrefix, botRuleSuffix)
}

func (s *Store) botHome(name, gateway string) (string, error) {
	if !validateName(gateway) {
		return "", &InvalidNameError{Name: gateway}
	}
	return s.home(name)
}
