package memorycmd

import (
	"context"
	"errors"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/memory"
)

type recallAsk struct {
	items  *int
	tokens *int
}

type recallReply struct {
	Items        *int `json:"items,omitempty"`
	BudgetTokens *int `json:"budgettokens,omitempty"`
	UsedTokens   *int `json:"usedtokens,omitempty"`
}

func (c commands) recallSettings(ctx context.Context, input command.Input) (contracts.Result, error) {
	ask, err := c.recallAsk(input)
	if err != nil {
		return contracts.Result{}, err
	}
	settings, err := c.writeRecall(ctx, ask)
	if err != nil {
		return contracts.Result{}, err
	}
	reply := c.recallReply(settings)
	return cli.Rendered(reply, func(messages *clitext.Messages, lang i18n.Language) (string, error) {
		return recallLines(messages.For(lang), reply), nil
	}), nil
}

func (c commands) writeRecall(ctx context.Context, ask recallAsk) (memory.RecallSettings, error) {
	var settings memory.RecallSettings
	var err error
	if ask.items == nil && ask.tokens == nil {
		settings, err = c.Settings.Read()
	} else {
		err = c.Settings.Change(ctx, func(current *memory.RecallSettings) {
			if ask.items != nil {
				current.Items = *ask.items
			}
			if ask.tokens != nil {
				current.Tokens = *ask.tokens
			}
			settings = *current
		})
	}
	if broken, ok := errors.AsType[*memory.SettingsError](err); ok {
		return memory.RecallSettings{}, c.refusedWith(clitext.HostFaultMemoryRecallSettingsUnreadable, clitext.Params{clitext.ParamPath: broken.Path}, err)
	}
	return settings, err
}

func (c commands) recallAsk(input command.Input) (recallAsk, error) {
	var ask recallAsk
	if raw := input.Get(paramItems); raw != "" {
		count, err := c.itemsOf(raw)
		if err != nil {
			return recallAsk{}, err
		}
		ask.items = &count
	}
	if raw := input.Get(paramBudgetTokens); raw != "" {
		tokens, err := c.tokensOf(raw)
		if err != nil {
			return recallAsk{}, err
		}
		ask.tokens = &tokens
	}
	return ask, nil
}

func (c commands) itemsOf(raw string) (int, error) {
	count, err := strconv.Atoi(raw)
	if err != nil || count < 0 {
		return 0, c.refused(clitext.HostFaultMemoryRecallItemsInvalid, clitext.Params{clitext.ParamValue: raw})
	}
	if count > memory.MaxRecallItems {
		return 0, c.refused(clitext.HostFaultMemoryRecallItemsMax, clitext.Params{clitext.ParamValue: raw, clitext.ParamMax: memory.MaxRecallItems})
	}
	return count, nil
}

func (c commands) tokensOf(raw string) (int, error) {
	tokens, err := strconv.Atoi(raw)
	if err != nil || tokens < 0 {
		return 0, c.refused(clitext.HostFaultMemoryRecallBudgetInvalid, clitext.Params{clitext.ParamValue: raw})
	}
	if tokens > 0 && tokens < c.RecallFloor {
		return 0, c.refused(clitext.HostFaultMemoryRecallBudgetMin, clitext.Params{clitext.ParamValue: raw, clitext.ParamMin: c.RecallFloor})
	}
	return tokens, nil
}

func (c commands) recallReply(settings memory.RecallSettings) recallReply {
	reply := recallReply{Items: positive(settings.Items), BudgetTokens: positive(settings.Tokens)}
	if counts, err := c.Ledger(); err == nil {
		reply.UsedTokens = counts.Used
	}
	return reply
}

func positive(value int) *int {
	if value <= 0 {
		return nil
	}
	return &value
}

func recallLines(text *clitext.Translator, reply recallReply) string {
	var lines []string
	if reply.Items != nil {
		lines = append(lines, text.Text(clitext.HostMemoryRecallItems, clitext.Params{clitext.ParamValue: *reply.Items}))
	}
	if reply.BudgetTokens != nil {
		lines = append(lines, text.Text(clitext.HostMemoryRecallBudget, clitext.Params{clitext.ParamValue: *reply.BudgetTokens}))
	}
	if len(lines) == 0 {
		lines = append(lines, text.Text(clitext.HostMemoryRecallNone, nil))
	}
	if reply.UsedTokens != nil {
		lines = append(lines, text.Text(clitext.HostMemoryRecallUsed, clitext.Params{clitext.ParamValue: *reply.UsedTokens}))
	}
	return strings.Join(lines, "\n")
}

func (c commands) refused(key clitext.Key, params clitext.Params) error {
	return c.refusedWith(key, params, nil)
}

func (c commands) refusedWith(key clitext.Key, params clitext.Params, cause error) error {
	return clitext.Refuse(c.Messages, clitext.Refusal{Key: key, Params: clitext.Printable(params), Cause: cause})
}
