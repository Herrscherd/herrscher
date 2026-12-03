package bridge

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/skills"
)

type skillMenuFloorError struct {
	menu  int
	floor int
}

func (e *skillMenuFloorError) Error() string {
	return fmt.Sprintf("skills menu budget of %d tokens is below the %d the menu needs", e.menu, e.floor)
}

var errSkillsOff = errors.New("skills are off for this backend or configuration")

// BudgetReader returns the skills budget of a session. The bridge calls it on every turn, so an edit to the budget applies from the next turn on.
type BudgetReader func() (skills.Budget, error)

// AgentBudgetReader reads the skills budget stored for the named agent on every call.
func AgentBudgetReader(agentsRoot, name string) BudgetReader {
	return func() (skills.Budget, error) {
		return AgentSkillBudget(agentsRoot, name)
	}
}

// AgentSkillBudget returns the skills budget stored for the named agent, or the unbounded zero budget when no agent is named.
func AgentSkillBudget(agentsRoot, name string) (skills.Budget, error) {
	if name == "" {
		return skills.Budget{}, nil
	}
	stored, err := agent.NewStore(agentsRoot).SkillsBudget(name)
	if err != nil {
		return skills.Budget{}, asBudgetReadError(agent.BudgetSkills, err)
	}
	return skills.Budget{Menu: stored.MenuTokens, Expansions: stored.ExpansionTokens}, nil
}

func skillBudgetText(err error, messages *bridgeMessages, lang i18n.Language) string {
	if read, ok := errors.AsType[*budgetReadError](err); ok {
		return messages.render(lang, read.key(), map[string]any{detailParam: budgetCause(read.err)})
	}
	if broken, ok := budgetErrorOf(err, agent.BudgetSkills); ok {
		key := "skills.budget.malformed"
		if broken.Directory {
			key = "skills.budget.directory"
		}
		return messages.render(lang, key, map[string]any{agentParam: broken.Name, detailParam: budgetCause(broken.Err)})
	}
	if floor, ok := errors.AsType[*skillMenuFloorError](err); ok {
		return messages.render(lang, "skills.budget.floor", map[string]any{"Menu": floor.menu, "Floor": floor.floor})
	}
	return err.Error()
}

func budgetCause(err error) string {
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		return pathErr.Err.Error()
	}
	return err.Error()
}

func budgetErrorOf(err error, kind agent.BudgetKind) (*agent.BudgetError, bool) {
	broken, ok := errors.AsType[*agent.BudgetError](err)
	return broken, ok && broken.Kind == kind
}

func isSkillBudgetRefusal(err error) bool {
	if isBudgetError(err, agent.BudgetSkills) || isBudgetReadError(err, agent.BudgetSkills) {
		return true
	}
	floor, ok := errors.AsType[*skillMenuFloorError](err)
	return ok && floor != nil
}

func checkMenuFloor(eng *skills.Engine, budget skills.Budget, messages *bridgeMessages) error {
	if budget.Menu <= 0 {
		return nil
	}
	floor := max(
		eng.MenuFloor(newSkillNotices(i18n.English, messages)),
		eng.MenuFloor(newSkillNotices(i18n.French, messages)),
	)
	if budget.Menu < floor {
		return &skillMenuFloorError{menu: budget.Menu, floor: floor}
	}
	return nil
}

type skillNotices struct {
	lang     i18n.Language
	messages *bridgeMessages
}

func newSkillNotices(lang i18n.Language, messages *bridgeMessages) skillNotices {
	return skillNotices{lang: lang, messages: messages}
}

func (n skillNotices) MenuMore(hidden int, dirs []string) string {
	return n.messages.render(n.lang, "skills.menu.more", map[string]any{"Count": hidden, "Dirs": strings.Join(dirs, ", ")})
}

func (n skillNotices) ExpansionCut(name, path string) string {
	return n.messages.render(n.lang, "skills.expansion.cut", map[string]any{"Name": name, "Path": path})
}

type skillSession struct {
	backend  contracts.Backend
	dir      string
	budget   BudgetReader
	messages *bridgeMessages
	engine   *skills.Engine
	warned   string
}

func newSkillSession(backend contracts.Backend, dir string, budget BudgetReader) *skillSession {
	return &skillSession{backend: backend, dir: dir, budget: budget, messages: newBridgeMessages()}
}

func (s *skillSession) resolve() (*skills.Engine, error) {
	if n, ok := skillNativeOf(s.backend); ok && n.NativeSkills() {
		return nil, errSkillsOff
	}
	cfg, err := config.Load(config.DefaultPath())
	if err != nil {
		if _, invalid := errors.AsType[config.SwitchValueError](err); invalid {
			s.warned = ""
			return nil, err
		}
		return nil, s.unreadable(err)
	}
	s.warned = ""
	var extra []string
	if cfg.Skills != nil {
		if cfg.Skills.Enabled != nil && !*cfg.Skills.Enabled {
			return nil, errSkillsOff
		}
		extra = cfg.Skills.Roots
	}
	budget, err := s.currentBudget()
	if err != nil {
		return nil, err
	}
	if s.engine == nil {
		s.engine = skills.NewEngine(skills.Roots(s.dir, extra))
	}
	s.engine.SetBudget(budget)
	if err := checkMenuFloor(s.engine, budget, s.messages); err != nil {
		return nil, err
	}
	return s.engine, nil
}

func (s *skillSession) currentBudget() (skills.Budget, error) {
	if s.budget == nil {
		return skills.Budget{}, nil
	}
	return s.budget()
}

func (s *skillSession) unreadable(err error) error {
	if msg := err.Error(); msg != s.warned {
		s.warned = msg
		logger.Warn("config unreadable; skills disabled", "err", err)
	}
	return &skillConfigUnreadableError{err: err}
}

type skillConfigUnreadableError struct {
	err error
}

func (e *skillConfigUnreadableError) Error() string {
	return "config unreadable, skills disabled: " + e.err.Error()
}

func (e *skillConfigUnreadableError) Unwrap() []error {
	return []error{errSkillsOff, e.err}
}

func skillConfigNotice(err error, lang i18n.Language) (string, bool) {
	if _, ok := errors.AsType[*skillConfigUnreadableError](err); ok {
		return newBridgeMessages().render(lang, "skills.config_unreadable", nil), true
	}
	switchErr, ok := errors.AsType[config.SwitchValueError](err)
	if !ok {
		return "", false
	}
	return newBridgeMessages().render(lang, "skills.config_switch", map[string]any{
		nameParam:  switchErr.Key,
		valueParam: switchErr.Shown(),
	}), true
}

func withSkillNotice(out string, err error, lang i18n.Language) string {
	notice, ok := skillConfigNotice(err, lang)
	if !ok {
		return out
	}
	if out == "" {
		return errPrefix + notice
	}
	return errPrefix + notice + "\n\n" + out
}
