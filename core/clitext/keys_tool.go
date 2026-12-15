package clitext

import (
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/timeline"
)

// Keys of the lines that show one tool call of a turn: its outcome, duration and tokens.
const (
	ToolSucceeded      = "cli.tool.succeeded"
	ToolFailed         = "cli.tool.failed"
	ToolFailedNoReason = "cli.tool.failed_no_reason"
	ToolUnfinished     = "cli.tool.unfinished"
	ToolBound          = "cli.tool.bound"
)

func toolKeys() map[Key][]string {
	return map[Key][]string{
		ToolSucceeded:      {ParamCall, ParamDuration, ParamTokens},
		ToolFailed:         {ParamCall, ParamDuration, ParamTokens, ParamReason},
		ToolFailedNoReason: {ParamCall, ParamDuration, ParamTokens},
		ToolUnfinished:     {ParamCall},
		ToolBound:          {ParamLimit},
	}
}

// ToolCallLine picks the key and the params of the line that shows call in lang.
func ToolCallLine(lang i18n.Language, call timeline.Call) (Key, Params) {
	if !call.Finished() {
		return ToolUnfinished, Params{ParamCall: call.Label()}
	}
	params := Params{
		ParamCall:     call.Label(),
		ParamDuration: FormatDuration(lang, time.Duration(*call.DurationMs)*time.Millisecond),
		ParamTokens:   FormatNumber(lang, float64(max(call.Tokens, 0)), 0),
	}
	if call.State == contracts.ToolCallFailed {
		if call.Error == "" {
			return ToolFailedNoReason, params
		}
		params[ParamReason] = call.Error
		return ToolFailed, params
	}
	return ToolSucceeded, params
}

// ToolCallText renders the line of call in lang with text.
func ToolCallText(text func(Key, Params) (string, error), lang i18n.Language, call timeline.Call) (string, error) {
	key, params := ToolCallLine(lang, call)
	return text(key, params)
}
