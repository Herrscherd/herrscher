package host

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	sessionParam     = "Session"
	connRefParam     = "ref"
	connOwnerParam   = "owner"
	connDefaultParam = "default"
	connTokenParam   = "token"
	connEntryParam   = "Entry"
	connTimeLayout   = "2006-01-02 15:04"
)

var (
	errConnectionRefMissing    = errors.New("herrscher: name the connection, for example `herrscher connection list` shows the identifiers")
	errConnectionManaged       = errors.New("herrscher: the connection is stored elsewhere: remove an account with `herrscher account remove`, a connector with the remove verb of its family, or a provider key in the configuration")
	errConnectionNeedsOperator = errors.New("herrscher: the connection verbs are run by the owner or the operator only; until a role is granted, only the local owner runs them")
	errConnectionType          = errors.New("herrscher: a declared connection has a type that is neither a vendor nor a connector family")
	errConnectionTokenVendor   = errors.New("herrscher: --token applies only to a connection whose backend takes a token: drop --token")
	errConnectionTokenEmpty    = errors.New("herrscher: the token is empty; paste the long-lived token printed by the setup command of the backend")
)

type connectionRow struct {
	ID       string     `json:"id"`
	Type     string     `json:"type"`
	Owner    string     `json:"owner"`
	Source   string     `json:"source"`
	Default  bool       `json:"default"`
	LastUsed *time.Time `json:"lastUsed,omitempty"`
}

func addConnectionCommands(reg *cli.Registry, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, catalog connectionCatalog) error {
	secrets := consoleSecrets()
	tokens := defaultConnectionTokens()
	return addVerbs(
		reg,
		connectionListVerb(messages, cliMessages, lang, store, catalog),
		connectionAddVerb(messages, cliMessages, lang, store, catalog, secrets, tokens),
		connectionRemoveVerb(messages, store, catalog, tokens),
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
	entries, err := connectionsOf(messages, catalog, store)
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
			clitext.ParamOwner:    row.Owner,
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
		row := connectionRow{ID: entry.ID, Type: entry.Type, Owner: state.LocalPersonID, Source: entry.Source}
		if mark, marked := byID[entry.ID]; marked {
			row.Owner, row.Default, row.LastUsed = mark.Owner, mark.Default, mark.LastUsed
		}
		rows = append(rows, row)
	}
	return rows
}

func lastUsedText(cliMessages *clitext.Messages, lang i18n.Language, lastUsed *time.Time) string {
	if lastUsed == nil {
		return replyText(cliMessages, lang).Text(clitext.HostConnectionNever, nil)
	}
	return lastUsed.Format(connTimeLayout)
}

func connectionAddVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, catalog connectionCatalog, secrets secretSource, tokens connectionTokens) contracts.Cmd {
	return contracts.New("connection", "add").
		Help(clitext.CmdHelpConnectionAdd).
		ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
		ValueParam(connOwnerParam, clitext.CmdParamConnectionOwner, false).
		Param(connDefaultParam, clitext.CmdParamConnectionDefault, false).
		Param(connTokenParam, clitext.CmdParamConnectionOAuth, false).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(addConnectionWithToken(ctx, messages, cliMessages, lang(), store, catalog, secrets, tokens, in))
		})
}

func addConnection(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, catalog connectionCatalog, input contracts.Input) (string, error) {
	connID, err := declareConnection(ctx, messages, store, catalog, input)
	if err != nil {
		return "", err
	}
	return replyText(cliMessages, lang).Text(clitext.HostConnectionAdded, clitext.Params{clitext.ParamID: connID}), nil
}

func declareConnection(ctx context.Context, messages *hostMessages, store *state.State, catalog connectionCatalog, input contracts.Input) (string, error) {
	ref, err := connectionIDOperand(input)
	if err != nil {
		return "", err
	}
	connType, name, _ := strings.Cut(ref, ":")
	if !declarableType(connType, catalog.families) {
		return "", wrapHost(messages, errConnectionType, "connection.type_unknown", map[string]any{nameParam: connType})
	}
	owner := strings.TrimSpace(input.Get(connOwnerParam))
	if owner == "" {
		owner = state.LocalPersonID
	}
	if _, found := store.FindPerson(owner); !found {
		return "", wrapHost(messages, state.ErrUnknownPerson, "connection.unknown_owner", map[string]any{nameParam: owner})
	}
	if name == "" {
		name = owner
	}
	if _, err = contracts.ParseProfileName(name); err != nil {
		return "", wrapHost(messages, err, "connection.name_invalid", map[string]any{nameParam: name})
	}
	connID := connType + ":" + name
	unlock, err := lockConnectionIDs(ctx, store.Path())
	if err != nil {
		return "", err
	}
	defer unlock()
	if err = store.AddDeclaredConnection(connID, connType, owner, input.Bool(connDefaultParam), catalog.liveness(messages)); err != nil {
		return "", connectionStoreError(messages, err, connID)
	}
	return connID, nil
}

func addConnectionWithToken(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, catalog connectionCatalog, secrets secretSource, tokens connectionTokens, input contracts.Input) (string, error) {
	if !input.Bool(connTokenParam) {
		return addConnection(ctx, messages, cliMessages, lang, store, catalog, input)
	}
	connID, err := declareConnection(ctx, messages, store, catalog, input)
	if err != nil {
		return "", err
	}
	connType, _, _ := strings.Cut(connID, ":")
	token, err := readConnectionToken(cliMessages, lang, secrets, connType)
	if err != nil {
		return "", rollbackConnection(ctx, store, connID, err)
	}
	if err = storeConnectionToken(ctx, messages, store, tokens, connID, token); err != nil {
		return "", rollbackConnection(ctx, store, connID, err)
	}
	return replyText(cliMessages, lang).Text(clitext.HostConnectionAdded, clitext.Params{clitext.ParamID: connID}), nil
}

func storeConnectionToken(ctx context.Context, messages *hostMessages, store *state.State, tokens connectionTokens, connID, token string) error {
	unlock, err := lockConnectionIDs(ctx, store.Path())
	if err != nil {
		return err
	}
	defer unlock()
	if !store.HasDeclaredConnection(connID) {
		return connectionStoreError(messages, state.ErrConnectionUnknown, connID)
	}
	if err = tokens.store(ctx, connID, token); err != nil {
		return wrapHost(messages, err, "connection.token_store", map[string]any{nameParam: connID})
	}
	return nil
}

func readConnectionToken(cliMessages *clitext.Messages, lang i18n.Language, secrets secretSource, connType string) (string, error) {
	if _, declared := declaration.Token(connType); !declared {
		return "", errConnectionTokenVendor
	}
	secret, err := secrets.read(cliMessages, lang)
	if err != nil {
		return "", err
	}
	token := strings.TrimSpace(secret)
	if token == "" {
		return "", errConnectionTokenEmpty
	}
	return token, nil
}

func rollbackConnection(ctx context.Context, store *state.State, connID string, cause error) error {
	unlock, err := lockConnectionIDs(ctx, store.Path())
	if err != nil {
		return errors.Join(cause, err)
	}
	defer unlock()
	if !store.HasDeclaredConnection(connID) {
		return cause
	}
	return errors.Join(cause, store.RemoveDeclaredConnection(connID))
}

func declarableType(connType string, families []string) bool {
	return slices.Contains(declaredConnectionKinds(), connType) || slices.Contains(families, connType)
}

func connectionRemoveVerb(messages *hostMessages, store *state.State, catalog connectionCatalog, tokens connectionTokens) contracts.Cmd {
	return contracts.New("connection", "remove").
		Help(clitext.CmdHelpConnectionRemove).
		ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return contracts.Result{}, removeConnectionWithToken(ctx, messages, store, catalog, tokens, in)
		})
}

func removeConnection(messages *hostMessages, store *state.State, catalog connectionCatalog, input contracts.Input) error {
	connID, err := connectionIDOperand(input)
	if err != nil {
		return err
	}
	entries, err := catalog.entries(messages)
	if err != nil {
		return err
	}
	if _, stored := findConnection(entries, connID); stored {
		return errConnectionManaged
	}
	return connectionStoreError(messages, store.RemoveDeclaredConnection(connID), connID)
}

func removeConnectionWithToken(ctx context.Context, messages *hostMessages, store *state.State, catalog connectionCatalog, tokens connectionTokens, input contracts.Input) error {
	connID, err := connectionIDOperand(input)
	if err != nil {
		return err
	}
	unlock, err := lockConnectionIDs(ctx, store.Path())
	if err != nil {
		return err
	}
	defer unlock()
	if removeErr := removeConnection(messages, store, catalog, input); removeErr != nil {
		return removeErr
	}
	if _, declared := connectionTokenOf(connID); declared {
		if err = tokens.forget(ctx, connID); err != nil {
			return wrapHost(messages, err, "connection.token_forget", map[string]any{nameParam: connID, connEntryParam: tokenVaultName(tokenPrefixOf(connID), connID)})
		}
	}
	return nil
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
	entries, err := connectionsOf(messages, catalog, store)
	if err != nil {
		return "", err
	}
	entry, found := findConnection(entries, connID)
	if !found {
		return "", connectionStoreError(messages, state.ErrConnectionUnknown, connID)
	}
	if err := store.SetDefaultConnection(connID, entry.Type, catalog.liveness(messages)); err != nil {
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
	if err == nil {
		return nil
	}
	params := map[string]any{nameParam: connID}
	switch {
	case errors.Is(err, state.ErrConnectionUnknown):
		return wrapHost(messages, err, "connection.unknown", params)
	case errors.Is(err, state.ErrConnectionExists):
		return wrapHost(messages, err, "connection.exists", params)
	}
	if inUse, ok := errors.AsType[*state.ConnectionInUseError](err); ok {
		return wrapHost(messages, err, "connection.in_use", map[string]any{nameParam: connID, sessionParam: inUse.Session})
	}
	return err
}
