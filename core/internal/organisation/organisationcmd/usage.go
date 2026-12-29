package organisationcmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/localized"
)

const costDecimals = 2

var errEmptyValue = localized.NewSentinel(clitext.HostFaultUsageEmptyValue, "usage: an empty value is not accepted")

type usageLine struct {
	Key   string  `json:"key"`
	Calls int     `json:"calls"`
	In    int64   `json:"in"`
	Out   int64   `json:"out"`
	Cost  float64 `json:"cost"`
}

type usageReport struct {
	Org         string      `json:"org"`
	Connections []usageLine `json:"connections,omitempty"`
	Members     []usageLine `json:"members"`
}

func (c commands) usage(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, err := c.orgOperand(input)
	if err != nil {
		return contracts.Result{}, err
	}
	query, err := usageQueryOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	report, err := c.Organisations.Usage(ctx, name, query)
	if err != nil {
		return contracts.Result{}, err
	}
	view := usageReport{Org: report.Org, Connections: usageLines(report.Connections), Members: usageLines(report.Members)}
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
		return c.usageText(view), nil
	}), nil
}

func usageQueryOf(input command.Input) (organisation.UsageQuery, error) {
	period, periodGiven := input.Lookup(paramRange)
	member, memberGiven := input.Lookup(paramMember)
	if (periodGiven && period == "") || (memberGiven && member == "") {
		return organisation.UsageQuery{}, errEmptyValue
	}
	return organisation.UsageQuery{Period: period, Member: member}, nil
}

func usageLines(lines []organisation.UsageLine) []usageLine {
	rows := make([]usageLine, 0, len(lines))
	for _, line := range lines {
		rows = append(rows, usageLine(line))
	}
	return rows
}

func (c commands) usageText(report usageReport) string {
	rows := make([]string, 0, len(report.Connections)+len(report.Members))
	for _, line := range report.Connections {
		rows = append(rows, c.text(clitext.HostOrgUsageConnection, c.usageParams(line, clitext.ParamConnection)))
	}
	for _, line := range report.Members {
		rows = append(rows, c.text(clitext.HostOrgUsageMember, c.usageParams(line, clitext.ParamPerson)))
	}
	if len(rows) == 0 {
		return c.text(clitext.HostOrgUsageEmpty, nil)
	}
	return strings.Join(rows, "\n")
}

func (c commands) usageParams(line usageLine, keyParam string) clitext.Params {
	lang := c.Language()
	return clitext.Params{
		keyParam:           line.Key,
		clitext.ParamCalls: line.Calls,
		clitext.ParamIn:    clitext.FormatNumber(lang, float64(line.In), 0),
		clitext.ParamOut:   clitext.FormatNumber(lang, float64(line.Out), 0),
		clitext.ParamCost:  clitext.FormatNumber(lang, line.Cost, costDecimals),
	}
}
