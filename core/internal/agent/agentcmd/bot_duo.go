package agentcmd

import (
	"context"
	"encoding/json"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

const (
	verbDuo   = "duo"
	paramWhen = "when"
)

type botDuo struct {
	When string `json:"when"`
}

func (c commands) setDuo(_ context.Context, input command.Input) (contracts.Result, error) {
	text, _ := input.Lookup(paramWhen)
	moment, err := agent.ParseDuoMoment(text)
	if err != nil {
		words := agent.DuoMomentWords()
		return contracts.Result{}, c.failure(err, clitext.HostErrBotValue, clitext.Params{
			clitext.ParamField:   paramWhen,
			clitext.ParamValue:   strings.TrimSpace(text),
			clitext.ParamChoices: clitext.Choices(words),
		})
	}
	if err := c.Agents.SetDuo(moment); err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostBotDuoSet, clitext.Params{clitext.ParamState: c.text(duoKey(moment), nil)}), nil
}

func duoKey(moment agent.DuoMoment) clitext.Key {
	if moment == agent.DuoTurn {
		return clitext.HostBotDuoTurn
	}
	if moment == agent.DuoPullRequest {
		return clitext.HostBotDuoPullRequest
	}
	return clitext.HostBotDuoRequest
}

func duoOf(duo agent.Duo) botDuo {
	return botDuo{When: duo.Moment.String()}
}

func duoListing(list botList, duo agent.Duo) contracts.Result {
	return cli.Rendered(list, func(messages *clitext.Messages, lang i18n.Language) (string, error) {
		moment, err := messages.Text(lang, duoKey(duo.Moment), nil)
		if err != nil {
			return "", err
		}
		line, err := messages.Text(lang, clitext.HostBotDuoLine, clitext.Params{clitext.ParamState: moment})
		if err != nil {
			return "", err
		}
		reviewer, err := reviewerLine(messages, lang, duo.Reviewer)
		if err != nil {
			return "", err
		}
		encoded, err := json.Marshal(list)
		if err != nil {
			return "", err
		}
		return strings.Join([]string{line, reviewer, string(encoded)}, "\n"), nil
	})
}

func reviewerLine(messages *clitext.Messages, lang i18n.Language, reviewer string) (string, error) {
	if reviewer == "" {
		return messages.Text(lang, clitext.HostBotDuoNoReviewer, nil)
	}
	return messages.Text(lang, clitext.HostBotDuoReviewer, clitext.Params{clitext.ParamName: reviewer})
}
