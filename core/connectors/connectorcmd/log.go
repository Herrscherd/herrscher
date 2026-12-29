package connectorcmd

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
)

const (
	logDefault = 50
	logMaximum = 1000
)

func (c *Commands) log(ctx context.Context, input command.Input) (contracts.Result, error) {
	limit := logDefault
	if raw := strings.TrimSpace(input.Get(paramLimit)); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			return contracts.Result{}, errLogLimit
		}
		limit = min(parsed, logMaximum)
	}
	filter := connectors.Filter{Instance: cli.FirstOperand(input.Get(c.family), input.Rest), Agent: strings.TrimSpace(input.Get(paramAgent))}
	caller, err := c.caller(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	switch named := strings.TrimSpace(input.Get(paramSession)); {
	case caller.Session != "" && caller.Incarnation == "":
		return contracts.Result{}, connectors.ErrNoIncarnation
	case caller.Session != "":
		filter.Incarnation = caller.Incarnation
	case named != "":
		filter = c.sessionFilter(filter, named)
	}
	log, err := c.needs.Service.Log(filter, limit)
	if err != nil {
		return contracts.Result{}, err
	}
	lang := c.language(ctx)
	return cli.Rendered(log, func(*clitext.Messages, i18n.Language) (string, error) {
		return c.logText(lang, log), nil
	}), nil
}

func (c *Commands) logText(lang i18n.Language, log connectors.Log) string {
	lines := make([]string, 0, len(log.Entries)+1)
	for index := range log.Entries {
		entry := &log.Entries[index]
		line := journalLine(entry, c.needs.Messages.For(lang))
		if entry.Suppressed > 0 {
			line += "  " + c.textIn(lang, clitext.HostConnectorLogSuppressed, clitext.Params{clitext.ParamCount: entry.Suppressed})
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		lines = append(lines, c.textIn(lang, clitext.HostConnectorLogEmpty, clitext.Params{clitext.ParamFamily: c.family}))
	}
	if log.Unreadable > 0 {
		lines = append(lines, c.textIn(lang, clitext.HostConnectorLogUnreadable, clitext.Params{clitext.ParamCount: log.Unreadable}))
	}
	return strings.Join(lines, "\n")
}

func (c *Commands) sessionFilter(filter connectors.Filter, name string) connectors.Filter {
	if filter.Incarnation = c.needs.Callers.Incarnation(name); filter.Incarnation == "" {
		filter.Session = name
	}
	return filter
}

func reasonKey(reason connectors.Reason) (clitext.Key, bool) {
	switch reason {
	case connectors.ReasonRefused:
		return clitext.HostConnectorReasonRefused, true
	case connectors.ReasonOperatorOnly:
		return clitext.HostConnectorReasonOperatorOnly, true
	case connectors.ReasonOperatorOnlyParam:
		return clitext.HostConnectorReasonOperatorOnlyParam, true
	case connectors.ReasonJournalFull:
		return clitext.HostConnectorReasonJournalFull, true
	case connectors.ReasonFailed:
		return clitext.HostConnectorReasonFailed, true
	case connectors.ReasonCopyNotPlaced:
		return clitext.HostConnectorReasonCopyNotPlaced, true
	case connectors.ReasonPruned:
		return clitext.HostConnectorReasonPruned, true
	case connectors.ReasonPathNotUTF8:
		return clitext.HostConnectorReasonPathNotUTF8, true
	case connectors.ReasonPathControl:
		return clitext.HostConnectorReasonPathControl, true
	case connectors.ReasonPathInvisible:
		return clitext.HostConnectorReasonPathInvisible, true
	case connectors.ReasonUnknownOperation:
		return clitext.HostConnectorReasonUnknownOperation, true
	case connectors.ReasonLocalSymlink:
		return clitext.HostFaultConnectorLocalSymlink, true
	case connectors.ReasonLocalShortName:
		return clitext.HostFaultConnectorLocalShortName, true
	case connectors.ReasonLocalPathProtected:
		return clitext.HostFaultConnectorLocalProtected, true
	case connectors.ReasonLocalPathOutside:
		return clitext.HostFaultConnectorLocalOutside, true
	}
	return "", false
}

func outcomeKey(outcome connectors.Outcome) clitext.Key {
	switch outcome {
	case connectors.OutcomeDone:
		return clitext.HostConnectorOutcomeDone
	case connectors.OutcomeRefused:
		return clitext.HostConnectorOutcomeRefused
	case connectors.OutcomeFailed:
		return clitext.HostConnectorOutcomeFailed
	case connectors.OutcomeUnsent:
		return clitext.HostConnectorOutcomeUnsent
	case connectors.OutcomeRequested:
		return clitext.HostConnectorOutcomeRequested
	}
	return clitext.HostConnectorOutcomeUnknown
}

func journalReasonParams(entry *connectors.Entry) clitext.Params {
	if entry.Reason != connectors.ReasonPruned {
		return nil
	}
	return clitext.Params{clitext.ParamCount: entry.Count}
}

func journalOutcome(outcome connectors.Outcome, translator *clitext.Translator) string {
	return translator.Text(outcomeKey(outcome), nil)
}

func journalLine(entry *connectors.Entry, translator *clitext.Translator) string {
	who := entry.Session
	if who == "" {
		who = "operator"
	}
	if entry.Agent != "" {
		who += " (" + entry.Agent + ")"
	}
	path := entry.Path
	if len(entry.Paths) > 1 {
		path = cli.CommandLine(entry.Paths)
	}
	line := fmt.Sprintf("%s  %s  %s %s:%s  %s", entry.Time.UTC().Format(time.RFC3339), who, entry.Op, entry.Instance, path, journalOutcome(entry.Outcome, translator))
	if entry.Bytes > 0 {
		line += fmt.Sprintf("  %d bytes", entry.Bytes)
	}
	if key, known := reasonKey(entry.Reason); known {
		reason := translator.Text(key, journalReasonParams(entry))
		if entry.Cause != "" {
			reason += clitext.DetailOf(translator, entry.Cause)
		}
		line += "  " + reason
	}
	return line
}
