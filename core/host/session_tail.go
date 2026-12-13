package host

import (
	"context"
	"encoding/json"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/sessiontail"
)

const paramLines = "lines"

func sessionTailVerb(store *state.State, partDir string) contracts.Cmd {
	return contracts.New(nsSession, "tail").
		Help(clitext.CmdHelpSessionTail).
		Param(paramName, clitext.CmdParamSessionTailName, true).
		ValueParam(paramLines, clitext.CmdParamSessionTailLines, false).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			lines, err := sessionTailHistory(store, partDir, input.Get(paramName), input.Get(paramLines))
			if err != nil {
				return contracts.Result{}, err
			}
			raw, err := json.Marshal(lines)
			return contracts.DataResult(string(raw)), err
		})
}

func sessionTailHistory(store *state.State, partDir, name, rawLines string) ([]sessiontail.Line, error) {
	if _, ok := store.FindSession(name); !ok {
		return nil, &NotFoundError{Kind: kindSession, Name: name}
	}
	limit, err := sessiontail.ParseLines(rawLines)
	if err != nil {
		return nil, wrapHost(err, "session.tail_lines", map[string]any{"Raw": rawLines, "Max": sessiontail.MaxLines})
	}
	entries := state.ReadTranscript(state.TranscriptPath(partDir, name), limit)
	lines := sessiontail.FromTranscript(name, entries)
	if lines == nil {
		lines = []sessiontail.Line{}
	}
	return lines, nil
}
