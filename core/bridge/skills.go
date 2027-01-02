package bridge

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/config"
)

type skillMenuFloorError struct {
	menu  int
	floor int
}

func (e *skillMenuFloorError) Error() string {
	return fmt.Sprintf("skills menu budget of %d tokens is below the %d the menu needs", e.menu, e.floor)
}

var errSkillsOff = errors.New("skills are off for this backend or configuration")

func checkMenuFloor(eng SkillEngine, menu int, messages *bridgeMessages) error {
	if menu <= 0 {
		return nil
	}
	floor := max(
		eng.MenuFloor(newSkillNotices(i18n.English, messages).MenuMore),
		eng.MenuFloor(newSkillNotices(i18n.French, messages).MenuMore),
	)
	if menu < floor {
		return &skillMenuFloorError{menu: menu, floor: floor}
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
	backend       backend.Backend
	dir           string
	budget        func() (SkillBudget, error)
	offered       Skills
	projectionErr string
	provided      map[string]int
	learned       map[string]string
	diverged      string
	setAside      string
	unseen        string
	log           *slog.Logger
	messages      *bridgeMessages
	engine        SkillEngine
	warned        string
	hiddenWarned  string
	hiddenApplied bool
}

func newSkillSession(log *slog.Logger, turnEngine backend.Backend, dir string, budgets Budgets, offered Skills) *skillSession {
	return &skillSession{backend: turnEngine, dir: dir, budget: budgets.skillReader(), offered: offered, log: log, messages: newBridgeMessages(log)}
}

func (s *skillSession) resolve() (SkillEngine, error) {
	s.syncProjection()
	if s.offered.Open == nil {
		return nil, errSkillsOff
	}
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
	budget, err := s.budget()
	if err != nil {
		return nil, err
	}
	if s.engine == nil {
		s.engine = s.offered.Open(s.dir, cfg.SkillRoots(), s.offered.Projection.Dir)
	}
	s.engine.LimitMenu(budget.Menu)
	s.engine.LimitExpansions(budget.Expansions)
	s.applyHidden()
	if err := checkMenuFloor(s.engine, budget.Menu, s.messages); err != nil {
		return nil, err
	}
	return s.engine, nil
}

func (s *skillSession) syncProjection() {
	if s.offered.Projection.Sync == nil {
		return
	}
	report, err := s.offered.Projection.Sync()
	s.provided = report.Provided
	s.reportProjectionErr(err)
	s.reportDiverged(report.Diverged)
	s.reportSetAside(report.SetAside)
	s.reportUnseen(report.Unseen)
}

func (s *skillSession) reportSetAside(copies []string) {
	if len(copies) == 0 {
		s.setAside = ""
		return
	}
	if joined := strings.Join(copies, ", "); joined != s.setAside {
		s.setAside = joined
		s.log.Warn("skill copies set aside: moved out of the session folder and kept, the session no longer loads them", "copies", copies)
	}
}

func (s *skillSession) reportUnseen(names []string) {
	if len(names) == 0 {
		s.unseen = ""
		return
	}
	if joined := strings.Join(names, ", "); joined != s.unseen {
		s.unseen = joined
		s.log.Warn("active skills not projected: the session's person cannot see them", "skills", names)
	}
}

func (s *skillSession) reportProjectionErr(err error) {
	if err == nil {
		s.projectionErr = ""
		return
	}
	if msg := err.Error(); msg != s.projectionErr {
		s.projectionErr = msg
		s.log.Warn("skill projection failed; the turn goes on", "err", err)
	}
}

func (s *skillSession) reportDiverged(copies []string) {
	if len(copies) == 0 {
		s.diverged = ""
		return
	}
	if joined := strings.Join(copies, ", "); joined != s.diverged {
		s.diverged = joined
		s.log.Warn("skill copies changed by hand are kept as they are", "copies", copies)
	}
}

func (s *skillSession) applyHidden() {
	if s.offered.Hidden == nil {
		return
	}
	hidden, err := s.offered.Hidden()
	if hidden != nil {
		s.engine.SetHidden(hidden)
		s.hiddenApplied = true
	}
	if err == nil {
		s.hiddenWarned = ""
		return
	}
	if msg := err.Error(); msg != s.hiddenWarned {
		s.hiddenWarned = msg
		s.warnHiddenUnreadable(err)
	}
}

func (s *skillSession) warnHiddenUnreadable(err error) {
	if s.hiddenApplied {
		s.log.Warn("skill activation unreadable; previous skills kept", "err", err)
		return
	}
	s.log.Warn("skill activation unreadable; no activation in force", "err", err)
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
