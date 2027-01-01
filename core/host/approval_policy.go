package host

import (
	"io"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/postureview"
)

func ruleBookOf(store *state.State) *approval.RuleBook {
	return approval.NewRuleBook(store, configuredLockedRules)
}

func configuredLockedRules() []string {
	cfg, err := config.Load(config.DefaultPath())
	if err != nil {
		return nil
	}
	return cfg.LockedRules()
}

func posturesOf(messages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, agents *agent.Store) postureview.Reader {
	return postureview.New(postureview.Needs{
		Store:  store,
		Rules:  ruleBookOf(store),
		Agents: agents,
		Report: func(trouble postureview.Trouble) { warnPosture(messages, lang, warn, trouble) },
	})
}

func warnPosture(messages *clitext.Messages, lang languageSource, warn io.Writer, trouble postureview.Trouble) {
	switch trouble.Kind {
	case postureview.TroubleLockedRule:
		warnLiveCaused(messages, warn, lang, trouble.Cause, clitext.WarnApprovalsLockedRule, clitext.Params{clitext.ParamRule: trouble.Rule})
	case postureview.TroubleStoredRule:
		warnLiveCaused(messages, warn, lang, trouble.Cause, clitext.WarnApprovalsStateRule, clitext.Params{clitext.ParamRule: trouble.Rule})
	case postureview.TroubleAgentFile:
		warnLiveCaused(messages, warn, lang, trouble.Cause, clitext.WarnApprovalsUnreadable, clitext.Params{clitext.ParamVaultPath: trouble.Path})
	case postureview.TroubleAgentRule:
		warnLiveCaused(messages, warn, lang, trouble.Cause, clitext.WarnApprovalsFile, clitext.Params{clitext.ParamVaultPath: trouble.Path})
	}
}
