package bridge

import (
	"errors"
	"os"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/skills"
)

func skillRoots(cwd string, extra []string) []string {
	roots := []string{
		filepath.Join(cwd, ".claude", "skills"),
		learnedRoot(cwd),
	}
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, filepath.Join(home, ".claude", "skills"))
	}
	return append(roots, extra...)
}

var errSkillsOff = errors.New("skills are off")

func newSkillEngine(backend contracts.Backend) (*skills.Engine, error) {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	return newSkillEngineIn(backend, cwd)
}

func newSkillEngineIn(backend contracts.Backend, cwd string) (*skills.Engine, error) {
	if n, ok := skillNativeOf(backend); ok && n.NativeSkills() {
		return nil, errSkillsOff
	}
	cfg, err := config.Load(config.DefaultPath())
	if err != nil {
		if _, invalid := errors.AsType[config.ContextDeltaValueError](err); invalid {
			return nil, err
		}
		logger.Warn("config unreadable; skills disabled", "err", err)
		return nil, errSkillsOff
	}
	var extra []string
	if cfg.Skills != nil {
		if cfg.Skills.Enabled != nil && !*cfg.Skills.Enabled {
			return nil, errSkillsOff
		}
		extra = cfg.Skills.Roots
	}
	return skills.NewEngine(skillRoots(cwd, extra)), nil
}

func skillConfigNotice(err error, lang i18n.Language) (string, bool) {
	switchErr, ok := errors.AsType[config.ContextDeltaValueError](err)
	if !ok {
		return "", false
	}
	return newBridgeMessages().render(lang, "skills.config_context_delta", map[string]any{
		nameParam:  "contextDelta.enabled",
		valueParam: switchErr.Raw,
		pathParam:  config.DefaultPath(),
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
