package agentcmd

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
)

const (
	paramStatus       = "status"
	paramActivity     = "activity"
	paramActivityText = "activity-text"
)

var errNoPresenceValues = errors.New("the gateway gives no presence value")

type presenceInput struct {
	Status   *string
	Activity *string
	Text     *string
}

func presenceOf(input command.Input) (presenceInput, error) {
	var presence presenceInput
	if text, given := input.Lookup(paramStatus); given {
		status := strings.TrimSpace(text)
		presence.Status = &status
	}
	if text, given := input.Lookup(paramActivity); given {
		activity := strings.TrimSpace(text)
		presence.Activity = &activity
	}
	if text, given := input.Lookup(paramActivityText); given {
		activityText, err := bots.ParseActivityText(paramActivityText, text)
		if err != nil {
			return presenceInput{}, err
		}
		presence.Text = &activityText
	}
	return presence, nil
}

func (p presenceInput) touched() bool {
	return p.Status != nil || p.Activity != nil || p.Text != nil
}

func (p presenceInput) asks() bool {
	return nonEmpty(p.Status) || nonEmpty(p.Activity) || nonEmpty(p.Text)
}

func (p presenceInput) listed() bool {
	return nonEmpty(p.Status) || nonEmpty(p.Activity)
}

func (p presenceInput) change() botRuleChange {
	return func(rule *bots.Rule) {
		rule.Status = textOf(p.Status, rule.Status)
		rule.Activity = textOf(p.Activity, rule.Activity)
		rule.ActivityText = textOf(p.Text, rule.ActivityText)
	}
}

func nonEmpty(text *string) bool {
	return text != nil && *text != ""
}

func textOf(text *string, kept string) string {
	if text == nil {
		return kept
	}
	return *text
}

func (c commands) checkPresence(ctx context.Context, name, kind string, presence presenceInput) error {
	if !presence.asks() {
		return nil
	}
	desk, hasDesk := c.deskOf(kind)
	if !hasDesk {
		return c.failure(errNoBotDesk, clitext.HostErrBotNoDesk, clitext.Params{clitext.ParamGateway: kind})
	}
	standing, err := c.readStanding(ctx, desk, name)
	if errors.Is(err, gateway.ErrNoOwnBot) {
		return c.failure(err, clitext.HostErrBotNoOwnBot, clitext.Params{clitext.ParamName: name, clitext.ParamGateway: kind})
	}
	if !presence.listed() {
		return nil
	}
	if err != nil {
		slog.Warn("bot presence list not read", "agent", name, "gateway", kind, "err", err)
		return c.noPresenceValues(err, kind)
	}
	if err := c.checkOffered(kind, paramStatus, presence.Status, statusValues(standing.Statuses)); err != nil {
		return err
	}
	return c.checkOffered(kind, paramActivity, presence.Activity, optionValues(standing.Activities))
}

func (c commands) readStanding(ctx context.Context, desk gateway.BotDesk, name string) (gateway.BotStanding, error) {
	bounded, cancel := context.WithTimeout(ctx, c.BotWait)
	defer cancel()
	return desk.BotStanding(bounded, name, c.Language())
}

func (c commands) noPresenceValues(cause error, kind string) error {
	return c.failure(cause, clitext.HostErrBotNoPresenceValues, clitext.Params{clitext.ParamGateway: kind})
}

func (c commands) checkOffered(kind, field string, asked *string, offered []string) error {
	if !nonEmpty(asked) {
		return nil
	}
	if len(offered) == 0 {
		return c.noPresenceValues(errNoPresenceValues, kind)
	}
	if err := bots.CheckChoice(field, *asked, offered); err != nil {
		return c.botRefused(err)
	}
	return nil
}

func statusValues(statuses []gateway.BotStatus) []string {
	values := make([]string, 0, len(statuses))
	for index := range statuses {
		values = append(values, statuses[index].Value)
	}
	return values
}

func optionValues(options []gateway.BotOption) []string {
	values := make([]string, 0, len(options))
	for index := range options {
		values = append(values, options[index].Value)
	}
	return values
}

func (c commands) refreshBot(ctx context.Context, name, kind string) bool {
	desk, hasDesk := c.deskOf(kind)
	if !hasDesk {
		return true
	}
	bounded, cancel := context.WithTimeout(ctx, c.BotWait)
	defer cancel()
	err := desk.RefreshBot(bounded, name)
	if err == nil || errors.Is(err, gateway.ErrNoOwnBot) {
		return true
	}
	slog.Warn("bot not refreshed", "agent", name, "gateway", kind, "err", err)
	return false
}

type sessionSwitch struct {
	given bool
	on    bool
}

func sessionSwitchOf(input command.Input) (sessionSwitch, error) {
	text, given := input.Lookup(paramShowSession)
	if !given {
		return sessionSwitch{}, nil
	}
	shown, err := bots.ParseSwitch(paramShowSession, text)
	if err != nil {
		return sessionSwitch{}, err
	}
	return sessionSwitch{given: true, on: shown}, nil
}

func (s sessionSwitch) shows() bool {
	return s.given && s.on
}

func (s sessionSwitch) change() botRuleChange {
	return func(rule *bots.Rule) { rule.ShowSession = s.on }
}

func (c commands) checkSessionShown(ctx context.Context, name, kind string) error {
	desk, hasDesk := c.deskOf(kind)
	if !hasDesk {
		return c.failure(errNoBotDesk, clitext.HostErrBotNoDesk, clitext.Params{clitext.ParamGateway: kind})
	}
	_, err := c.readStanding(ctx, desk, name)
	if errors.Is(err, gateway.ErrNoOwnBot) {
		return c.failure(err, clitext.HostErrBotNoOwnBot, clitext.Params{clitext.ParamName: name, clitext.ParamGateway: kind})
	}
	return nil
}
