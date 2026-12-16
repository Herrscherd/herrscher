package host

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declare"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

const (
	verbOrgUsage   = "usage"
	orgMemberParam = "member"
)

type orgUsageRow struct {
	Key   string  `json:"key"`
	Calls int     `json:"calls"`
	In    int64   `json:"in"`
	Out   int64   `json:"out"`
	Cost  float64 `json:"cost"`
}

type orgUsageReport struct {
	Org         string        `json:"org"`
	Connections []orgUsageRow `json:"connections,omitempty"`
	Members     []orgUsageRow `json:"members"`
}

type orgUsageTally map[string]*orgUsageRow

func (t orgUsageTally) add(key string, record *usage.Record) {
	row, ok := t[key]
	if !ok {
		row = &orgUsageRow{Key: key}
		t[key] = row
	}
	row.Calls++
	row.In += record.In
	row.Out += record.Out
	row.Cost += record.Cost
}

func (t orgUsageTally) rows() []orgUsageRow {
	rows := make([]orgUsageRow, 0, len(t))
	for _, key := range slices.Sorted(maps.Keys(t)) {
		rows = append(rows, *t[key])
	}
	return rows
}

func orgUsageVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, source *usageSource) contracts.Cmd {
	return declare.Cmd(contracts.New(nsOrg, verbOrgUsage).Reads().
		Help(clitext.CmdHelpOrgUsage).
		Param(orgMemberParam, clitext.CmdParamOrgMember, false).
		Param(usageParamRange, clitext.CmdHelpUsageRange, false).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(orgUsage(ctx, messages, cliMessages, lang(), store, source, in))
		}))
}

func orgUsage(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, source *usageSource, input contracts.Input) (string, error) {
	name, err := orgNameOf(messages, input)
	if err != nil {
		return "", err
	}
	person, err := actingPerson(ctx, messages, store)
	if err != nil {
		return "", err
	}
	if roleErr := store.RequireOrgRole(name, person, state.OrgRoleMember); roleErr != nil {
		return "", orgStoreError(messages, roleErr, name, person)
	}
	rng, err := usageRange(input)
	if err != nil {
		return "", err
	}
	member, given := input.Lookup(orgMemberParam)
	if given && member == "" {
		return "", usage.ErrEmptyValue
	}
	admin := store.RequireOrgRole(name, person, state.OrgRoleAdmin) == nil
	if !admin {
		if given && member != person {
			return "", orgStoreError(messages, store.RequireOrgRole(name, person, state.OrgRoleAdmin), name, person)
		}
		member = person
	}
	records, err := source.ledger.Records(rng)
	if err != nil {
		return "", err
	}
	report := orgUsageOf(name, records, orgConnectionIDs(store, name), member, admin)
	if input.JSON {
		body, marshalErr := json.Marshal(report)
		return string(body), marshalErr
	}
	return orgUsageText(report, cliMessages, lang), nil
}

func orgConnectionIDs(store *state.State, org string) map[string]bool {
	owner := state.OrgOwner(org)
	owned := make(map[string]bool)
	for _, mark := range store.SnapshotConnectionMarks() {
		if mark.Owner == owner {
			owned[mark.ID] = true
		}
	}
	return owned
}

func orgUsageOf(org string, records []usage.Record, owned map[string]bool, member string, admin bool) orgUsageReport {
	connections := make(orgUsageTally)
	members := make(orgUsageTally)
	for idx := range records {
		record := &records[idx]
		if !owned[record.Connection] || (member != "" && record.Person != member) {
			continue
		}
		members.add(record.Person, record)
		connections.add(record.Connection, record)
	}
	report := orgUsageReport{Org: org, Members: members.rows()}
	if admin {
		report.Connections = connections.rows()
	}
	return report
}

func orgUsageText(report orgUsageReport, cliMessages *clitext.Messages, lang i18n.Language) string {
	reply := replyText(cliMessages, lang)
	lines := make([]string, 0, len(report.Connections)+len(report.Members))
	for _, row := range report.Connections {
		lines = append(lines, reply.Text(clitext.HostOrgUsageConnection, orgUsageParams(row, lang, clitext.ParamConnection, row.Key)))
	}
	for _, row := range report.Members {
		lines = append(lines, reply.Text(clitext.HostOrgUsageMember, orgUsageParams(row, lang, clitext.ParamPerson, row.Key)))
	}
	if len(lines) == 0 {
		return reply.Text(clitext.HostOrgUsageEmpty, nil)
	}
	return strings.Join(lines, "\n")
}

const orgUsageCostDecimals = 2

func orgUsageParams(row orgUsageRow, lang i18n.Language, keyParam, key string) clitext.Params {
	return clitext.Params{
		keyParam:           key,
		clitext.ParamCalls: row.Calls,
		clitext.ParamIn:    clitext.FormatNumber(lang, float64(row.In), 0),
		clitext.ParamOut:   clitext.FormatNumber(lang, float64(row.Out), 0),
		clitext.ParamCost:  clitext.FormatNumber(lang, row.Cost, orgUsageCostDecimals),
	}
}
