package connectioncmd

import (
	"encoding/json"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

type listedRow struct {
	ID       string     `json:"id"`
	Type     string     `json:"type"`
	Owner    string     `json:"owner"`
	Source   string     `json:"source"`
	Default  bool       `json:"default"`
	LastUsed *time.Time `json:"lastUsed,omitempty"`
	KeyStore string     `json:"keyStore,omitempty"`
	KeyHint  string     `json:"keyHint,omitempty"`
	Issuer   string     `json:"issuer,omitempty"`
}

type listing []listedRow

func listingOf(listed []connection.Listed) listing {
	rows := make(listing, 0, len(listed))
	for index := range listed {
		rows = append(rows, listedRow(listed[index]))
	}
	return rows
}

func (rows listing) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	voice := messages.For(lang)
	if len(rows) == 0 {
		return voice.Text(clitext.HostConnectionListEmpty, nil), nil
	}
	lines := make([]string, 0, len(rows))
	for index := range rows {
		row := &rows[index]
		lines = append(lines, voice.Text(clitext.HostConnectionRow, clitext.Params{
			clitext.ParamID:       row.ID,
			clitext.ParamType:     row.Type,
			clitext.ParamOwner:    row.Owner,
			clitext.ParamSource:   row.Source,
			clitext.ParamDefault:  voice.Text(answerKey(row.Default), nil),
			clitext.ParamLastUsed: lastUsedText(messages, lang, row.LastUsed),
		}))
	}
	return strings.Join(lines, "\n"), nil
}

type shareListing []connection.Share

func (shares shareListing) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	if len(shares) == 0 {
		return messages.For(lang).Text(clitext.HostConnectionShareListEmpty, nil), nil
	}
	lines := make([]string, 0, len(shares))
	for idx := range shares {
		share := &shares[idx]
		lines = append(lines, messages.For(lang).Text(clitext.HostConnectionShareRow, clitext.Params{
			clitext.ParamID:        share.Connection,
			clitext.ParamTarget:    share.Kind + ":" + share.Target,
			clitext.ParamLevel:     share.Level.String(),
			clitext.ParamOrigin:    share.Origin,
			clitext.ParamGrantedBy: share.GrantedBy,
			clitext.ParamCreated:   share.CreatedAt.Format(clitext.MinuteLayout),
			clitext.ParamLastUsed:  lastUsedText(messages, lang, share.LastUsed),
		}))
	}
	return strings.Join(lines, "\n"), nil
}

type callGroup struct {
	Connection string            `json:"connection"`
	Calls      []json.RawMessage `json:"calls"`
	Skipped    int               `json:"skipped"`
	Truncated  bool              `json:"truncated"`
}

func groupOf(calls connection.Calls) callGroup {
	records := make([]json.RawMessage, 0, len(calls.Records))
	for _, record := range calls.Records {
		records = append(records, json.RawMessage(record))
	}
	return callGroup{Connection: calls.Connection, Calls: records, Skipped: calls.Skipped, Truncated: calls.Truncated}
}

type callListing callGroup

func (l callListing) MarshalJSON() ([]byte, error) {
	return json.Marshal(l.Calls)
}

func (l callListing) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	return callsText(messages, lang, callGroup(l)), nil
}

type groupedCalls []callGroup

func groupsOf(groups []connection.Calls) groupedCalls {
	views := make(groupedCalls, 0, len(groups))
	for _, group := range groups {
		views = append(views, groupOf(group))
	}
	return views
}

func (groups groupedCalls) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	sections := make([]string, 0, len(groups))
	for _, group := range groups {
		header := messages.For(lang).Text(clitext.HostConnectionLogGroup, clitext.Params{clitext.ParamConnection: group.Connection})
		sections = append(sections, header+"\n"+callsText(messages, lang, group))
	}
	return strings.Join(sections, "\n\n"), nil
}

func callsText(messages *clitext.Messages, lang i18n.Language, calls callGroup) string {
	text := callRows(messages, lang, calls)
	if calls.Skipped == 0 {
		return text
	}
	return text + "\n" + messages.For(lang).Text(clitext.HostConnectionLogSkipped, clitext.Params{clitext.ParamCount: calls.Skipped})
}

func callRows(messages *clitext.Messages, lang i18n.Language, calls callGroup) string {
	switch {
	case calls.Truncated:
		return messages.For(lang).Text(clitext.HostConnectionLogTruncated, nil)
	case len(calls.Calls) == 0:
		return messages.For(lang).Text(clitext.HostConnectionLogEmpty, nil)
	}
	rows := make([]string, 0, len(calls.Calls))
	for _, raw := range calls.Calls {
		var call *keyproxy.Call
		if err := json.Unmarshal(raw, &call); err != nil || call == nil {
			continue
		}
		rows = append(rows, callRow(messages, lang, call))
	}
	return strings.Join(rows, "\n")
}

func callRow(messages *clitext.Messages, lang i18n.Language, call *keyproxy.Call) string {
	row := messages.Line(lang, clitext.HostConnectionLogRow, clitext.Params{
		clitext.ParamTime:    call.Time.Format(clitext.MinuteLayout),
		clitext.ParamMethod:  call.Method,
		clitext.ParamPath:    call.Path,
		clitext.ParamStatus:  call.Status,
		clitext.ParamOutcome: string(call.Outcome),
		clitext.ParamLevel:   levelText(messages, lang, call.Level),
		clitext.ParamPerson:  call.Person,
		clitext.ParamSession: call.Session,
	})
	if call.FieldsCut {
		row += messages.For(lang).Text(clitext.HostConnectionLogCut, nil)
	}
	return row
}

func levelText(messages *clitext.Messages, lang i18n.Language, level contracts.Level) string {
	key, known := levelKey(level)
	if !known {
		return level.String()
	}
	return messages.For(lang).Text(key, nil)
}

func levelKey(level contracts.Level) (clitext.Key, bool) {
	switch level {
	case contracts.LevelRead:
		return clitext.HostConnectionLevelRead, true
	case contracts.LevelWrite:
		return clitext.HostConnectionLevelWrite, true
	case contracts.LevelSend:
		return clitext.HostConnectionLevelSend, true
	case contracts.LevelAdmin:
		return clitext.HostConnectionLevelAdmin, true
	}
	return "", false
}

func answerKey(yes bool) clitext.Key {
	if yes {
		return clitext.HostYes
	}
	return clitext.HostNo
}

func lastUsedText(messages *clitext.Messages, lang i18n.Language, lastUsed *time.Time) string {
	if lastUsed == nil {
		return messages.For(lang).Text(clitext.HostConnectionNever, nil)
	}
	return lastUsed.Format(clitext.MinuteLayout)
}
