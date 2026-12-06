package host

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	connRefParam     = "ref"
	connOwnerParam   = "owner"
	connDefaultParam = "default"
	connTimeLayout   = "2006-01-02 15:04"
)

var (
	errConnectionRefMissing    = errors.New("herrscher: name the connection, for example `herrscher connection add claude:max-1`")
	errConnectionRefInvalid    = errors.New("herrscher: a connection is type:name, with a type and a name without spaces or colons, such as claude:max-1")
	errConnectionManaged       = errors.New("herrscher: the connection is registered by a connector; remove the connector with its own remove verb")
	errConnectionNeedsOperator = errors.New("herrscher: the connection verbs are run by the owner or the operator only; until a role is granted, only the local owner runs them")
)

func addConnectionCommands(reg *cli.Registry, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) error {
	return addVerbs(reg,
		connectionAddVerb(messages, cliMessages, lang, store),
		connectionListVerb(cliMessages, lang, store),
		connectionRemoveVerb(messages, cliMessages, lang, store),
		connectionDefaultVerb(messages, cliMessages, lang, store),
	)
}

func connectionAddVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New("connection", "add").
		Help(clitext.CmdHelpConnectionAdd).
		ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
		Param(connOwnerParam, clitext.CmdParamConnectionOwner, true).
		Param(connDefaultParam, clitext.CmdParamConnectionMark, false).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(addConnection(cliMessages, lang(), store, messages, in))
		})
}

func addConnection(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, messages *hostMessages, input contracts.Input) (string, error) {
	owner := strings.TrimSpace(input.Get(connOwnerParam))
	if owner == "" {
		owner = state.LocalPersonID
	}
	connectionType, name, err := connectionRef(input, owner)
	if err != nil {
		return "", err
	}
	connID := connectionType + ":" + name
	connection := state.Connection{ID: connID, Type: connectionType, Owner: owner, Default: input.Bool(connDefaultParam)}
	if err := store.AddConnection(connection); err != nil {
		if errors.Is(err, state.ErrUnknownPerson) {
			return "", personStoreError(messages, err, owner)
		}
		return "", connectionStoreError(messages, err, connID)
	}
	return replyText(cliMessages, lang).Text(clitext.HostConnectionAdded, clitext.Params{clitext.ParamID: connID, clitext.ParamOwner: owner}), nil
}

func connectionRef(input contracts.Input, owner string) (string, string, error) {
	ref := strings.TrimSpace(firstOf(input.Get(connRefParam), input.Rest))
	if ref == "" {
		return "", "", errConnectionRefMissing
	}
	connectionType, name, named := strings.Cut(ref, ":")
	if !named {
		name = owner
	}
	if !validConnectionPart(connectionType) || !validConnectionPart(name) {
		return "", "", errConnectionRefInvalid
	}
	return connectionType, name, nil
}

func validConnectionPart(part string) bool {
	return part != "" && !strings.ContainsAny(part, " \t\n:")
}

func connectionListVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New("connection", "list").Reads().
		Help(clitext.CmdHelpConnectionList).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(listConnections(cliMessages, lang(), store, in.JSON))
		})
}

func listConnections(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, asJSON bool) (string, error) {
	connections := store.SnapshotConnections()
	sort.Slice(connections, func(i, j int) bool { return connections[i].ID < connections[j].ID })
	if asJSON {
		body, err := json.Marshal(connections)
		return string(body), err
	}
	if len(connections) == 0 {
		return replyText(cliMessages, lang).Text(clitext.HostConnectionListEmpty, nil), nil
	}
	var body strings.Builder
	for _, connection := range connections {
		row := replyText(cliMessages, lang).Text(clitext.HostConnectionRow, clitext.Params{
			clitext.ParamID:       connection.ID,
			clitext.ParamType:     connection.Type,
			clitext.ParamOwner:    connection.Owner,
			clitext.ParamDefault:  yesNo(cliMessages, lang, connection.Default),
			clitext.ParamLastUsed: lastUsedText(cliMessages, lang, connection.LastUsed),
		})
		body.WriteString(row + "\n")
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

func lastUsedText(cliMessages *clitext.Messages, lang i18n.Language, lastUsed *time.Time) string {
	if lastUsed == nil {
		return replyText(cliMessages, lang).Text(clitext.HostConnectionNever, nil)
	}
	return lastUsed.Format(connTimeLayout)
}

func connectionRemoveVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New("connection", "rm").
		Help(clitext.CmdHelpConnectionRemove).
		ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(removeConnection(cliMessages, lang(), store, messages, in))
		})
}

func removeConnection(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, messages *hostMessages, input contracts.Input) (string, error) {
	connID, err := connectionIDOperand(input)
	if err != nil {
		return "", err
	}
	if connection, ok := store.FindConnection(connID); ok && connection.Source != "" {
		return "", errConnectionManaged
	}
	found, err := store.RemoveConnection(connID)
	if err != nil {
		return "", connectionStoreError(messages, err, connID)
	}
	if !found {
		return "", connectionStoreError(messages, state.ErrConnectionUnknown, connID)
	}
	return replyText(cliMessages, lang).Text(clitext.HostConnectionRemoved, clitext.Params{clitext.ParamID: connID}), nil
}

func connectionDefaultVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New("connection", "default").
		Help(clitext.CmdHelpConnectionDefault).
		ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(defaultConnection(cliMessages, lang(), store, messages, in))
		})
}

func defaultConnection(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, messages *hostMessages, input contracts.Input) (string, error) {
	connID, err := connectionIDOperand(input)
	if err != nil {
		return "", err
	}
	connection, err := store.SetDefaultConnection(connID)
	if err != nil {
		return "", connectionStoreError(messages, err, connID)
	}
	return replyText(cliMessages, lang).Text(clitext.HostConnectionDefault, clitext.Params{clitext.ParamID: connection.ID}), nil
}

func connectionIDOperand(input contracts.Input) (string, error) {
	connID := strings.TrimSpace(firstOf(input.Get(connRefParam), input.Rest))
	if connID == "" {
		return "", errConnectionRefMissing
	}
	return connID, nil
}

func connectionStoreError(messages *hostMessages, err error, connID string) error {
	params := map[string]any{nameParam: connID}
	switch {
	case errors.Is(err, state.ErrConnectionExists):
		return wrapHost(messages, err, "connection.exists", params)
	case errors.Is(err, state.ErrConnectionUnknown):
		return wrapHost(messages, err, "connection.unknown", params)
	case errors.Is(err, state.ErrConnectionInUse):
		return wrapHost(messages, err, "connection.in_use", params)
	}
	return err
}
