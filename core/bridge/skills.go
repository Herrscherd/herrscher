package bridge

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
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

// HiddenReader returns the skills a session must not offer. The bridge calls it on every turn, so an activation changed from the CLI applies from the next turn on. A nil map with an error means the state could not be read and the set in force stays; a map with an error means the set applies and the problem is reported.
type HiddenReader func() (map[string]bool, error)

// LibraryHiddenReader reads the state on every call and hides with HiddenSkills.
func LibraryHiddenReader(statePath, libraryDir, dir, agentName, parent string) HiddenReader {
	return func() (map[string]bool, error) {
		live, err := state.ReadState(statePath)
		if err != nil {
			return nil, err
		}
		return HiddenSkills(live, libraryDir, dir, agentName, parent)
	}
}

// HiddenSkills returns the skills of the library that a session of the agent agentName, whose parent session is named parent, must not load in dir.
func HiddenSkills(live *state.State, libraryDir, dir, agentName, parent string) (map[string]bool, error) {
	standings, err := skilllibrary.Standings(skilllibrary.Open(libraryDir, nil), live.SkillActivationsFor(agentName, parent), dir)
	return skilllibrary.Hidden(standings), err
}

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
		return messages.renderCaused(lang, read.key(), nil, budgetCause(read.err))
	}
	if broken, ok := budgetErrorOf(err, agent.BudgetSkills); ok {
		key := "skills.budget.malformed"
		if broken.Directory {
			key = "skills.budget.directory"
		}
		return messages.renderCaused(lang, key, map[string]any{agentParam: broken.Name}, budgetCause(broken.Err))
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
	backend      contracts.Backend
	dir          string
	budget       BudgetReader
	hidden       HiddenReader
	log          *slog.Logger
	messages     *bridgeMessages
	engine       *skills.Engine
	warned       string
	hiddenWarned string
}

func newSkillSession(log *slog.Logger, backend contracts.Backend, dir string, budget BudgetReader) *skillSession {
	return &skillSession{backend: backend, dir: dir, budget: budget, log: log, messages: newBridgeMessages(log)}
}

func newHiddenSkillSession(log *slog.Logger, backend contracts.Backend, dir string, budget BudgetReader, hidden HiddenReader) *skillSession {
	session := newSkillSession(log, backend, dir, budget)
	session.hidden = hidden
	return session
}

func (s *skillSession) resolve() (*skills.Engine, error) {
	if n, ok := skillNativeOf(s.backend); ok && n.NativeSkills() {
		return nil, errSkillsOff
	}
	cfg, err := config.Load(config.DefaultPath())
	if err != nil {
		return nil, s.unreadable(err)
	}
	s.warned = ""
	if !cfg.SkillsOn() {
		return nil, errSkillsOff
	}
	budget, err := s.currentBudget()
	if err != nil {
		return nil, err
	}
	if s.engine == nil {
		s.engine = skills.NewEngine(skills.Roots(s.dir, cfg.SkillRoots()))
	}
	s.engine.SetBudget(budget)
	s.applyHidden()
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

func (s *skillSession) applyHidden() {
	if s.hidden == nil {
		return
	}
	hidden, err := s.hidden()
	if hidden != nil {
		s.engine.SetHidden(hidden)
	}
	if err == nil {
		s.hiddenWarned = ""
		return
	}
	if msg := err.Error(); msg != s.hiddenWarned {
		s.hiddenWarned = msg
		s.log.Warn("skill activation unreadable; previous skills kept", "err", err)
	}
}

func (s *skillSession) unreadable(err error) error {
	if msg := err.Error(); msg != s.warned {
		s.warned = msg
		s.log.Warn("config unreadable; skills disabled", "err", err)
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

func skillConfigNotice(log *slog.Logger, err error, lang i18n.Language) (string, bool) {
	if _, ok := errors.AsType[*skillConfigUnreadableError](err); !ok {
		return "", false
	}
	return newBridgeMessages(log).render(lang, "skills.config_unreadable", nil), true
}

func withSkillNotice(log *slog.Logger, out string, err error, lang i18n.Language) string {
	notice, ok := skillConfigNotice(log, err, lang)
	if !ok {
		return out
	}
	if out == "" {
		return errPrefix + notice
	}
	return errPrefix + notice + "\n\n" + out
}
