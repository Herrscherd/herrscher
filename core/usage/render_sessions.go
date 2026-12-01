package usage

import (
	"math"
	"strconv"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	shownSessionRows = 8
	shownToolRows    = 8
)

func sessionCostTable(rows []SessionRow, text *renderer) []string {
	if len(rows) == 0 {
		return nil
	}
	table := &termpaint.Table{Right: map[int]bool{1: true, 2: true}}
	table.Add(text.dimRow(text.text(clitext.SpendColSession, nil), text.text(clitext.SpendColCost, nil), text.text(clitext.SpendColCacheRead, nil))...)
	for _, row := range shownSessions(rows) {
		table.Add("  "+termpaint.Escape(row.Session).String(), formatMoney(text.lang, row.Cost), formatPercent(text.lang, row.CacheRatio))
	}
	return append(table.Lines(), moreSessionsLine(rows, text)...)
}

func sessionTokenTable(rows []SessionRow, text *renderer) []string {
	if len(rows) == 0 {
		return nil
	}
	table := &termpaint.Table{Right: map[int]bool{1: true, 2: true, 3: true}}
	table.Add(text.dimRow(text.text(clitext.SpendColSession, nil), text.text(clitext.SpendColVolume, nil), text.text(clitext.SpendColInjected, nil), text.text(clitext.SpendColToolOutput, nil))...)
	estimated := false
	for _, row := range shownSessions(rows) {
		injected := perTurnCell(text, row.Injection, clitext.SpendInjectedTokens)
		outputs := perTurnCell(text, row.Outputs, clitext.SpendToolOutputEstimate)
		estimated = estimated || injected.sized || outputs.sized
		table.Add("  "+termpaint.Escape(row.Session).String(), formatTokens(text.lang, row.Tokens.Total(), text), injected.text, outputs.text)
	}
	lines := append(table.Lines(), moreSessionsLine(rows, text)...)
	if !estimated {
		return lines
	}
	return append(lines, termpaint.Paint(text.pal.Dim, text.text(clitext.SpendInjectedEstimate, nil)))
}

type perTurnText struct {
	text  string
	sized bool
}

func perTurnCell(text *renderer, size TurnSize, key clitext.Key) perTurnText {
	average, ok := size.Average()
	if !ok {
		return perTurnText{text: text.text(clitext.SpendNotSized, nil)}
	}
	tokens := formatTokens(text.lang, int64(math.Round(average)), text)
	return perTurnText{text: text.text(key, clitext.Params{clitext.ParamTokens: tokens}), sized: true}
}

func sessionToolTable(tools []ToolRow, text *renderer) []string {
	if len(tools) == 0 {
		return nil
	}
	table := &termpaint.Table{Right: map[int]bool{1: true, 2: true}}
	table.Add(text.dimRow(text.text(clitext.SpendColTool, nil), text.text(clitext.SpendColCalls, nil), text.text(clitext.SpendColToolSize, nil))...)
	for _, tool := range tools[:min(len(tools), shownToolRows)] {
		table.Add("  "+termpaint.Escape(tool.Tool).String(), toolCallsCell(tool, text), toolSizeCell(tool, text))
	}
	lines := append([]string{termpaint.Paint(text.pal.Dim, text.text(clitext.SpendToolOutputTitle, nil))}, table.Lines()...)
	if hidden := len(tools) - shownToolRows; hidden > 0 {
		lines = append(lines, termpaint.Paint(text.pal.Dim, text.text(clitext.SpendMoreTools, clitext.Params{clitext.ParamCount: hidden})))
	}
	return lines
}

func toolCallsCell(tool ToolRow, text *renderer) string {
	if tool.Unmeasured == 0 {
		return strconv.Itoa(tool.Calls)
	}
	return text.text(clitext.SpendToolCallsUnmeasured, clitext.Params{clitext.ParamCalls: tool.Calls, clitext.ParamUnmeasured: tool.Unmeasured})
}

func toolSizeCell(tool ToolRow, text *renderer) string {
	if tool.Calls == 0 {
		return text.text(clitext.SpendNotSized, nil)
	}
	return text.text(clitext.SpendToolOutputEstimate, clitext.Params{clitext.ParamTokens: formatTokens(text.lang, tool.Tokens, text)})
}

func shownSessions(rows []SessionRow) []SessionRow {
	return rows[:min(len(rows), shownSessionRows)]
}

func moreSessionsLine(rows []SessionRow, text *renderer) []string {
	hidden := len(rows) - len(shownSessions(rows))
	if hidden == 0 {
		return nil
	}
	return []string{termpaint.Paint(text.pal.Dim, text.text(clitext.SpendMoreSessions, clitext.Params{clitext.ParamCount: hidden}))}
}
