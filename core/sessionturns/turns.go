// Package sessionturns groups a session transcript into turns and renders them for session history and session watch.
package sessionturns

import (
	"slices"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/timeline"
)

const (
	roleUser      = "user"
	roleAssistant = "assistant"
	moneyDecimals = 4
)

// Turn is one turn of a session as its transcript holds it, Finished telling whether the transcript holds its end.
type Turn struct {
	TurnID      string                   `json:"turn_id"`
	Started     string                   `json:"started,omitempty"`
	Prompt      string                   `json:"prompt,omitempty"`
	Reply       string                   `json:"reply,omitempty"`
	Notices     []string                 `json:"notices,omitempty"`
	Interrupted bool                     `json:"interrupted,omitempty"`
	Finished    bool                     `json:"finished"`
	TokensIn    int                      `json:"tokens_in,omitempty"`
	TokensOut   int                      `json:"tokens_out,omitempty"`
	CacheRead   int                      `json:"cache_read,omitempty"`
	CacheCreate int                      `json:"cache_create,omitempty"`
	DurMs       int                      `json:"dur_ms,omitempty"`
	Cost        float64                  `json:"cost,omitempty"`
	Tools       []timeline.Call          `json:"tools,omitempty"`
	Injected    []contracts.InjectedPart `json:"injected,omitempty"`
}

// Group rebuilds the turns of a transcript, in the order they started.
func Group(entries []state.TranscriptEntry) []Turn {
	var turns []Turn
	byID := make(map[string]int)
	for idx := range entries {
		entry := entries[idx]
		owner := ownerOf(turns, byID, entry)
		if owner < 0 {
			turns = append(turns, Turn{TurnID: entry.TurnID, Started: entry.Ts})
			owner = len(turns) - 1
		}
		absorb(&turns[owner], entry)
		if entry.TurnID != "" {
			byID[entry.TurnID] = owner
		}
	}
	for idx := range turns {
		if turns[idx].TurnID == "" {
			turns[idx].TurnID = strconv.Itoa(idx + 1)
		}
	}
	return turns
}

func ownerOf(turns []Turn, byID map[string]int, entry state.TranscriptEntry) int {
	if entry.TurnID != "" {
		if owner, known := byID[entry.TurnID]; known {
			return owner
		}
		return -1
	}
	if entry.Role == roleUser || len(turns) == 0 {
		return -1
	}
	return len(turns) - 1
}

func absorb(turn *Turn, entry state.TranscriptEntry) {
	if turn.TurnID == "" {
		turn.TurnID = entry.TurnID
	}
	switch {
	case entry.Kind == state.KindTurnInterrupted:
		turn.Interrupted = true
		turn.Finished = true
	case entry.Role == roleUser:
		turn.Prompt = joinText(turn.Prompt, entry.ShownText())
	case entry.Role == roleAssistant:
		turn.Finished = true
		turn.Reply = joinText(turn.Reply, entry.ShownText())
		turn.TokensIn += entry.TokensIn
		turn.TokensOut += entry.TokensOut
		turn.CacheRead += entry.CacheRead
		turn.CacheCreate += entry.CacheCreate
		turn.DurMs += entry.DurMs
		turn.Cost += entry.Cost
		turn.Tools = append(turn.Tools, entry.Tools...)
		if len(entry.Injected) > 0 {
			turn.Injected = entry.Injected
		}
	default:
		turn.Notices = append(turn.Notices, entry.ShownText())
	}
}

func joinText(have, more string) string {
	if have == "" {
		return more
	}
	return have + "\n" + more
}

// After returns the turns that follow the turn with the id, and false when no turn has that id.
func After(turns []Turn, id string) ([]Turn, bool) {
	index := slices.IndexFunc(turns, func(turn Turn) bool { return turn.TurnID == id })
	if index < 0 {
		return nil, false
	}
	return turns[index+1:], true
}

// Settled keeps the finished turns, the only ones a watch replays from the transcript.
func Settled(turns []Turn) []Turn {
	var settled []Turn
	for index := range turns {
		if turns[index].Finished {
			settled = append(settled, turns[index])
		}
	}
	return settled
}

// Texter renders the catalogue message of a key in the language the caller chose.
type Texter func(key clitext.Key, params clitext.Params) (string, error)

// RenderTurn renders one turn as session history and session watch show it, ending with an empty line.
func RenderTurn(text Texter, lang i18n.Language, turn Turn) (string, error) {
	var out strings.Builder
	writer := turnWriter{text: text, lang: lang, out: &out}
	if err := writer.turn(turn); err != nil {
		return "", err
	}
	return out.String(), nil
}

type turnWriter struct {
	text Texter
	lang i18n.Language
	out  *strings.Builder
}

func (w turnWriter) turn(turn Turn) error {
	if err := w.line(clitext.SessionHistoryTurn, clitext.Params{clitext.ParamID: turn.TurnID, clitext.ParamTime: turn.Started}); err != nil {
		return err
	}
	if err := w.exchange(turn); err != nil {
		return err
	}
	if err := w.tools(turn.Tools); err != nil {
		return err
	}
	if err := w.usage(turn); err != nil {
		return err
	}
	w.out.WriteString("\n")
	return nil
}

func (w turnWriter) exchange(turn Turn) error {
	if turn.Prompt != "" {
		if err := w.line(clitext.SessionHistoryPrompt, clitext.Params{clitext.ParamMessage: turn.Prompt}); err != nil {
			return err
		}
	}
	if turn.Reply != "" {
		if err := w.line(clitext.SessionHistoryReply, clitext.Params{clitext.ParamMessage: turn.Reply}); err != nil {
			return err
		}
	}
	for _, notice := range turn.Notices {
		if err := w.line(clitext.SessionHistoryNotice, clitext.Params{clitext.ParamMessage: notice}); err != nil {
			return err
		}
	}
	if turn.Interrupted {
		w.out.WriteString(clitext.RenderNotice(w.lang, contracts.Notice{Code: contracts.CodeTurnInterrupted}) + "\n")
	}
	return nil
}

func (w turnWriter) tools(calls []timeline.Call) error {
	for index := range calls {
		text, err := clitext.ToolCallText(w.text, w.lang, calls[index])
		if err != nil {
			return err
		}
		w.out.WriteString(text + "\n")
	}
	return nil
}

func (w turnWriter) usage(turn Turn) error {
	if turn.DurMs == 0 && turn.TokensOut == 0 && turn.Cost == 0 {
		return nil
	}
	return w.line(clitext.SessionHistoryUsage, clitext.Params{
		clitext.ParamDuration: clitext.FormatDuration(w.lang, time.Duration(turn.DurMs)*time.Millisecond),
		clitext.ParamIn:       clitext.FormatNumber(w.lang, float64(turn.TokensIn), 0),
		clitext.ParamOut:      clitext.FormatNumber(w.lang, float64(turn.TokensOut), 0),
		clitext.ParamCost:     "$" + clitext.FormatNumber(w.lang, turn.Cost, moneyDecimals),
	})
}

func (w turnWriter) line(key clitext.Key, params clitext.Params) error {
	text, err := w.text(key, params)
	if err != nil {
		return err
	}
	w.out.WriteString(text + "\n")
	return nil
}
