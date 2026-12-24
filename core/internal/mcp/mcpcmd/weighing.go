package mcpcmd

import (
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
)

func weighingText(text *clitext.Translator, agent string, weighing mcpregistry.Weighing) string {
	return resultsText(text, agent, weighing.Results) + profileNote(text, weighing.Selection)
}

func profileNote(text *clitext.Translator, selection mcpregistry.Selection) string {
	if selection.Role == "" {
		return ""
	}
	if !selection.Applied {
		return "\n" + text.Text(clitext.ToolWeightNoProfile, clitext.Params{clitext.ParamRole: selection.Role})
	}
	return "\n" + text.Text(clitext.MCPProfile, clitext.Params{
		clitext.ParamRole:    selection.Role,
		clitext.ParamKept:    namesOrNone(text, selection.Kept),
		clitext.ParamDropped: namesOrNone(text, selection.Dropped),
	})
}

func namesOrNone(text *clitext.Translator, names []string) string {
	if len(names) == 0 {
		return text.Text(clitext.MCPProfileNone, nil)
	}
	return strings.Join(names, ", ")
}

func resultsText(text *clitext.Translator, agent string, results []mcpweight.Result) string {
	if len(results) == 0 {
		return text.Text(clitext.ToolWeightNone, nil)
	}
	var body strings.Builder
	_, _ = body.WriteString(text.Text(clitext.ToolWeightHeader, clitext.Params{clitext.ParamAgent: agent}) + "\n")
	for index := range results {
		_, _ = body.WriteString(resultLine(text, results[index]) + "\n")
	}
	_, _ = body.WriteString(resultsTotal(text, results) + "\n")
	_, _ = body.WriteString(text.Text(clitext.ToolWeightEstimate, nil))
	return body.String()
}

func resultsTotal(text *clitext.Translator, results []mcpweight.Result) string {
	var total weightSum
	for index := range results {
		if results[index].Measured {
			total.tools += results[index].Tools
			total.bytes += results[index].Bytes
			total.tokens += results[index].Tokens
		}
	}
	return text.Text(clitext.ToolWeightTotal, clitext.Params{
		clitext.ParamTools:  total.tools,
		clitext.ParamBytes:  total.bytes,
		clitext.ParamTokens: total.tokens,
	})
}

func resultLine(text *clitext.Translator, result mcpweight.Result) string {
	if result.Measured {
		return measuredLine(text, result)
	}
	if result.Cause == mcpweight.CauseDisabled || result.Cause == mcpweight.CauseUnused {
		return withheldLine(text, result)
	}
	line := text.Text(clitext.ToolWeightFailed, clitext.Params{
		clitext.ParamName:      result.Name,
		clitext.ParamTransport: result.Transport,
	}) + clitext.DetailOf(text, text.Text(weightCauseKey(result.Cause), nil))
	return withServerStderr(text, line, result.Stderr)
}

func withheldLine(text *clitext.Translator, result mcpweight.Result) string {
	line := text.Text(clitext.ToolWeightWithheld, clitext.Params{
		clitext.ParamName:      result.Name,
		clitext.ParamTransport: result.Transport,
	})
	return line + clitext.DetailOf(text, text.Text(weightCauseKey(result.Cause), nil))
}

func measuredLine(text *clitext.Translator, result mcpweight.Result) string {
	line := text.Text(clitext.ToolWeightMeasured, clitext.Params{
		clitext.ParamName:      result.Name,
		clitext.ParamTransport: result.Transport,
		clitext.ParamTools:     result.Tools,
		clitext.ParamBytes:     result.Bytes,
		clitext.ParamTokens:    result.Tokens,
	})
	if result.Cause == "" {
		return line
	}
	stopped := text.Text(clitext.ToolWeightStopped, clitext.Params{
		clitext.ParamName: result.Name,
	}) + clitext.DetailOf(text, text.Text(weightCauseKey(result.Cause), nil))
	return withServerStderr(text, line+"\n"+stopped, result.Stderr)
}

func withServerStderr(text *clitext.Translator, line, stderr string) string {
	if stderr == "" {
		return line
	}
	return line + "\n" + text.Text(clitext.ToolWeightStderr, clitext.Params{clitext.ParamStderr: strconv.Quote(stderr)})
}

func weightCauseKey(cause mcpweight.Cause) clitext.Key {
	switch cause {
	case mcpweight.CauseNotStdio:
		return clitext.ToolWeightCauseNotStdio
	case mcpweight.CauseNotStarted:
		return clitext.ToolWeightCauseNotStarted
	case mcpweight.CauseStart:
		return clitext.ToolWeightCauseStart
	case mcpweight.CauseExited:
		return clitext.ToolWeightCauseExited
	case mcpweight.CauseTimeout:
		return clitext.ToolWeightCauseTimeout
	case mcpweight.CauseBudget:
		return clitext.ToolWeightCauseBudget
	case mcpweight.CauseCanceled:
		return clitext.ToolWeightCauseCanceled
	case mcpweight.CauseRejected:
		return clitext.ToolWeightCauseRejected
	case mcpweight.CauseTooLarge:
		return clitext.ToolWeightCauseTooLarge
	case mcpweight.CauseTooManyPages:
		return clitext.ToolWeightCauseTooMany
	case mcpweight.CauseStop:
		return clitext.ToolWeightCauseStop
	case mcpweight.CauseProtocol:
		return clitext.ToolWeightCauseProtocol
	case mcpweight.CauseDisabled:
		return clitext.ToolWeightCauseDisabled
	case mcpweight.CauseUnused:
		return clitext.ToolWeightCauseUnused
	}
	return clitext.ToolWeightCauseProtocol
}
