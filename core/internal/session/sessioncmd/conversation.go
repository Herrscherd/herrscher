package sessioncmd

import (
	"context"
	"fmt"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/slug"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/sessionturns"
)

const logLimit = 200

func (n ReadNeeds) log(ctx context.Context, input command.Input) (contracts.Result, error) {
	raw, given := input.Lookup(paramName)
	if !given {
		return contracts.Result{}, errMissingName
	}
	var entries []transcripts.Entry
	if name := slug.Of(raw); name != "" {
		entries = n.Conversations.LastEntries(name, cli.Limit(input, paramLimit, logLimit))
	}
	text := logText(entries, clitext.CallerLanguage(ctx, n.Language))
	if text == "" {
		text = n.text(clitext.SessionLogEmpty, nil)
	}
	return shown(cli.Rows(entries), text), nil
}

func logText(entries []transcripts.Entry, lang i18n.Language) string {
	var out strings.Builder
	for idx := range entries {
		if said := saidIn(entries[idx], lang); said != "" {
			fmt.Fprintf(&out, "%s %s\n", entries[idx].Role, said)
		}
	}
	return out.String()
}

func saidIn(entry transcripts.Entry, lang i18n.Language) string {
	if entry.Kind == transcripts.KindTurnInterrupted {
		return clitext.RenderNotice(lang, contracts.Notice{Code: contracts.CodeTurnInterrupted})
	}
	return entry.ShownText()
}

func (n ReadNeeds) history(ctx context.Context, input command.Input) (contracts.Result, error) {
	raw, given := input.Lookup(paramName)
	if !given {
		return contracts.Result{}, errMissingName
	}
	turns, err := n.turnsOf(raw, input)
	if err != nil {
		return contracts.Result{}, err
	}
	lang := clitext.CallerLanguage(ctx, n.Language)
	return cli.Rendered(cli.Rows(turns), func(messages *clitext.Messages, _ i18n.Language) (string, error) {
		return historyText(messages, lang, turns)
	}), nil
}

func (n ReadNeeds) turnsOf(raw string, input command.Input) ([]sessionturns.Turn, error) {
	name := slug.Of(raw)
	if name == "" {
		return nil, &roster.NotFoundError{Name: raw}
	}
	entries, known := n.Conversations.Conversation(name)
	if !known {
		return nil, &roster.NotFoundError{Name: raw}
	}
	turns := sessionturns.Group(entries)
	since, given := input.Lookup(paramSince)
	if !given {
		return turns, nil
	}
	after, found := sessionturns.After(turns, since)
	if !found {
		return nil, &cli.InvalidValueError{Field: paramSince, Value: since}
	}
	return after, nil
}

func historyText(messages *clitext.Messages, lang i18n.Language, turns []sessionturns.Turn) (string, error) {
	if len(turns) == 0 {
		return messages.Text(lang, clitext.SessionHistoryEmpty, nil)
	}
	var out strings.Builder
	for idx := range turns {
		text, err := sessionturns.RenderTurn(func(key clitext.Key, params clitext.Params) (string, error) {
			return messages.Text(lang, key, params)
		}, lang, turns[idx])
		if err != nil {
			return "", err
		}
		out.WriteString(text)
	}
	return out.String(), nil
}
