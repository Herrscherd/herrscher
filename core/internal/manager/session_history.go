package manager

import (
	"context"
	"os"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/session/roster"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/slug"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/sessionturns"
)

const sinceParam = "since"

func (h *Handler) sessionHistoryRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	raw, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	name := slug.Of(raw)
	if !h.hasHistory(name) {
		return contracts.Result{}, &roster.NotFoundError{Name: raw}
	}
	turns := sessionturns.Group(state.ReadTranscript(h.log, state.TranscriptPath(h.partDir, name), 0))
	if since, given := input.Lookup(sinceParam); given {
		after, found := sessionturns.After(turns, since)
		if !found {
			return contracts.Result{}, &cli.InvalidValueError{Field: sinceParam, Value: since}
		}
		turns = after
	}
	if turns == nil {
		turns = []sessionturns.Turn{}
	}
	lang := clitext.CallerLanguage(ctx, h.currentLanguage)
	if len(turns) == 0 {
		return cli.Rendered(turns, func(*clitext.Messages, i18n.Language) (string, error) {
			return h.textIn(lang, clitext.SessionHistoryEmpty, nil), nil
		}), nil
	}
	return cli.Rendered(turns, func(*clitext.Messages, i18n.Language) (string, error) { return h.renderHistory(turns, lang) }), nil
}

func (h *Handler) hasHistory(name string) bool {
	if name == "" || !sessionNameRe.MatchString(name) {
		return false
	}
	if _, err := os.Stat(state.TranscriptPath(h.partDir, name)); err == nil {
		return true
	}
	if h.st == nil {
		return false
	}
	_, known := h.st.FindSession(name)
	return known
}

func (h *Handler) renderHistory(turns []sessionturns.Turn, lang i18n.Language) (string, error) {
	var out strings.Builder
	for index := range turns {
		rendered, err := sessionturns.RenderTurn(h.turnTexter(lang), lang, turns[index])
		if err != nil {
			return "", err
		}
		out.WriteString(rendered)
	}
	return out.String(), nil
}

func (h *Handler) turnTexter(lang i18n.Language) sessionturns.Texter {
	return func(key clitext.Key, params clitext.Params) (string, error) {
		return h.textIn(lang, key, params), nil
	}
}
