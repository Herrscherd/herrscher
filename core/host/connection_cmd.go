package host

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	sessionParam   = "Session"
	connRefParam   = "ref"
	connTimeLayout = "2006-01-02 15:04"
)

var (
	errConnectionRefMissing    = errors.New("herrscher: name the connection, for example `herrscher connection list` shows the identifiers")
	errConnectionManaged       = errors.New("herrscher: the connection is stored elsewhere: remove an account with `herrscher account remove`, a connector with the remove verb of its family, or a provider key in the configuration")
	errConnectionNeedsOperator = errors.New("herrscher: the connection verbs are run by the owner or the operator only; until a role is granted, only the local owner runs them")
)

type connectionRow struct {
	ID       string     `json:"id"`
	Type     string     `json:"type"`
	Source   string     `json:"source"`
	Default  bool       `json:"default"`
	LastUsed *time.Time `json:"lastUsed,omitempty"`
}

func addConnectionCommands(reg *cli.Registry, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, catalog connectionCatalog) error {
	return addVerbs(reg,
		connectionListVerb(messages, cliMessages, lang, store, catalog),
		connectionRemoveVerb(messages, catalog),
		connectionDefaultVerb(messages, cliMessages, lang, store, catalog),
	)
}

func connectionListVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, catalog connectionCatalog) contracts.Cmd {
	return contracts.New("connection", "list").Reads().
		Help(clitext.CmdHelpConnectionList).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(listConnections(messages, cliMessages, lang(), store, catalog, in.JSON))
		})
}

func listConnections(messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, catalog connectionCatalog, asJSON bool) (string, error) {
	entries, err := catalog.entries(messages)
	if err != nil {
		return "", err
	}
	rows := connectionRows(sortedConnections(entries), store.SnapshotConnectionMarks())
	if asJSON {
		body, marshalErr := json.Marshal(rows)
		return string(body), marshalErr
	}
	if len(rows) == 0 {
		return replyText(cliMessages, lang).Text(clitext.HostConnectionListEmpty, nil), nil
	}
	var body strings.Builder
	for _, row := range rows {
		line := replyText(cliMessages, lang).Text(clitext.HostConnectionRow, clitext.Params{
			clitext.ParamID:       row.ID,
			clitext.ParamType:     row.Type,
			clitext.ParamSource:   row.Source,
			clitext.ParamDefault:  yesNo(cliMessages, lang, row.Default),
			clitext.ParamLastUsed: lastUsedText(cliMessages, lang, row.LastUsed),
		})
		body.WriteString(line + "\n")
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

func connectionRows(entries []connectionEntry, marks []state.ConnectionMark) []connectionRow {
	byID := make(map[string]state.ConnectionMark, len(marks))
	for _, mark := range marks {
		byID[mark.ID] = mark
	}
	rows := make([]connectionRow, 0, len(entries))
	for _, entry := range entries {
		mark := byID[entry.ID]
		rows = append(rows, connectionRow{ID: entry.ID, Type: entry.Type, Source: entry.Source, Default: mark.Default, LastUsed: mark.LastUsed})
	}
	return rows
}

func lastUsedText(cliMessages *clitext.Messages, lang i18n.Language, lastUsed *time.Time) string {
	if lastUsed == nil {
		return replyText(cliMessages, lang).Text(clitext.HostConnectionNever, nil)
	}
	return lastUsed.Format(connTimeLayout)
}

func connectionRemoveVerb(messages *hostMessages, catalog connectionCatalog) contracts.Cmd {
	return contracts.New("connection", "rm").
		Help(clitext.CmdHelpConnectionRemove).
		ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return contracts.Result{}, removeConnection(messages, catalog, in)
		})
}

func removeConnection(messages *hostMessages, catalog connectionCatalog, input contracts.Input) error {
	connID, err := connectionIDOperand(input)
	if err != nil {
		return err
	}
	entries, err := catalog.entries(messages)
	if err != nil {
		return err
	}
	if _, found := findConnection(entries, connID); !found {
		return connectionStoreError(messages, state.ErrConnectionUnknown, connID)
	}
	return errConnectionManaged
}

func connectionDefaultVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, catalog connectionCatalog) contracts.Cmd {
	return contracts.New("connection", "default").
		Help(clitext.CmdHelpConnectionDefault).
		ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(defaultConnection(messages, cliMessages, lang(), store, catalog, in))
		})
}

func defaultConnection(messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, catalog connectionCatalog, input contracts.Input) (string, error) {
	connID, err := connectionIDOperand(input)
	if err != nil {
		return "", err
	}
	entries, err := catalog.entries(messages)
	if err != nil {
		return "", err
	}
	entry, found := findConnection(entries, connID)
	if !found {
		return "", connectionStoreError(messages, state.ErrConnectionUnknown, connID)
	}
	if err := store.SetDefaultConnection(connID, entry.Type, liveConnections(entries)); err != nil {
		return "", connectionStoreError(messages, err, connID)
	}
	return replyText(cliMessages, lang).Text(clitext.HostConnectionDefault, clitext.Params{clitext.ParamID: connID}), nil
}

func connectionIDOperand(input contracts.Input) (string, error) {
	connID := strings.TrimSpace(firstOf(input.Get(connRefParam), input.Rest))
	if connID == "" {
		return "", errConnectionRefMissing
	}
	return connID, nil
}

func connectionStoreError(messages *hostMessages, err error, connID string) error {
	if errors.Is(err, state.ErrConnectionUnknown) {
		return wrapHost(messages, err, "connection.unknown", map[string]any{nameParam: connID})
	}
	return err
}

func connectionInUseError(messages *hostMessages, connID, session string) error {
	return wrapHost(messages, state.ErrConnectionInUse, "connection.in_use", map[string]any{nameParam: connID, sessionParam: session})
}
