package host

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/connlog"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	sessionParam          = "Session"
	connRefParam          = "ref"
	connOwnerParam        = "owner"
	connDefaultParam      = "default"
	connSubscriptionParam = "subscription"
	connTokenParam        = "token"
	connEntryParam        = "Entry"
	connTimeLayout        = "2006-01-02 15:04"
	connSessionParam      = "session"
	connLimitParam        = "limit"
	connGroupParam        = "group"
	connectionLogDefault  = 50
	connectionLogMaximum  = 500
)

var (
	errConnectionLimit         = localized.NewSentinel(clitext.HostFaultConnectionLimit, "herrscher: the connection log limit must be a positive whole number")
	errConnectionLimitMaximum  = localized.NewSentinel(clitext.HostFaultConnectionLimitMaximum, "herrscher: the connection log limit is capped: ask for a smaller number of calls")
	errConnectionLogNone       = localized.NewSentinel(clitext.HostConnectionLogNone, "herrscher: no connection you can manage")
	errConnectionLogRight      = localized.NewSentinel(clitext.HostFaultConnectionLogRight, "herrscher: reading this connection's log needs the manage right on the connection: its owner, a holder of the highest shared level, or the super admin")
	errConnectionRefMissing    = localized.NewSentinel(clitext.HostFaultConnectionRefMissing, "herrscher: name the connection, for example `herrscher connection list` shows the identifiers")
	errConnectionManaged       = localized.NewSentinel(clitext.HostFaultConnectionManaged, "herrscher: the connection is stored elsewhere: remove an account with `herrscher account remove`, a connector with the remove verb of its family, or a provider key in the configuration")
	errConnectionNeedsOperator = localized.NewSentinel(clitext.HostFaultConnectionOperator, "herrscher: the connection verbs are run by the owner or the operator only; until a role is granted, only the local owner runs them")
	errConnectionType          = localized.NewSentinel(clitext.HostFaultConnectionType, "herrscher: a declared connection has a type that is neither a vendor nor a connector family")
	errConnectionTokenVendor   = localized.NewSentinel(clitext.HostFaultConnectionAuthVendor, "herrscher: --token applies only to a connection whose backend takes a token: drop --token")
	errConnectionTokenEmpty    = localized.NewSentinel(clitext.HostFaultConnectionBlankInput, "herrscher: the token is empty; paste the long-lived token printed by the setup command of the backend")
)

type connectionRow struct {
	ID       string     `json:"id"`
	Type     string     `json:"type"`
	Owner    string     `json:"owner"`
	Source   string     `json:"source"`
	Default  bool       `json:"default"`
	LastUsed *time.Time `json:"lastUsed,omitempty"`
	KeyHint  string     `json:"keyHint,omitempty"`
}

func addConnectionCommands(reg *cli.Registry, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, catalog connectionCatalog, relay *relayHub, sessions *sessionTable) error {
	secrets := consoleSecrets()
	tokens := defaultConnectionTokens()
	if sessions != nil {
		sessions.liveness = catalog.liveness(messages)
	}
	{
		var verbs cli.Declared
		verbs.Add(connectionListVerb(messages, cliMessages, lang, store, catalog))
		verbs.Add(connectionAddVerb(messages, cliMessages, lang, store, catalog, secrets, tokens))
		verbs.Add(connectionRemoveVerb(messages, store, catalog, tokens, relay))
		verbs.Add(connectionDefaultVerb(messages, cliMessages, lang, store, catalog))
		verbs.Add(connectionRevokeVerb(cliMessages, lang, relay, store))
		verbs.Add(connectionLogVerb(messages, cliMessages, lang, relay, store))
		verbs.Add(connectionShareVerb(messages, cliMessages, lang, store, catalog, relay))
		verbs.Add(connectionUnshareVerb(cliMessages, lang, store, relay))
		verbs.Add(connectionRequestVerb(messages, cliMessages, lang, store, catalog, sessions))
		return verbs.AddTo(reg)
	}
}

func connectionRevokeVerb(cliMessages *clitext.Messages, lang languageSource, relay *relayHub, store *state.State) (contracts.Cmd, error) {
	return contracts.New("connection", "revoke").Access("connection", contracts.LevelWrite).
		Help(clitext.CmdHelpConnectionRevoke).
		ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
		ValueParam(connSessionParam, clitext.CmdParamConnectionSession, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(revokeRelayedGrants(ctx, cliMessages, lang(), relay, store, input))
		})
}

func revokeRelayedGrants(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, relay *relayHub, store *state.State, input contracts.Input) (string, error) {
	connID := optionalConnectionOperand(input)
	session := strings.TrimSpace(input.Get(connSessionParam))
	if connID == "" && session == "" {
		return "", errConnectionRefMissing
	}
	if err := requireRevoke(ctx, store, connID, session); err != nil {
		return "", err
	}
	ended := relay.revoke(connID, session)
	return replyText(cliMessages, lang).Text(clitext.HostConnectionRevoked, clitext.Params{clitext.ParamCount: ended}), nil
}

func connectionLogVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, relay *relayHub, store *state.State) (contracts.Cmd, error) {
	return contracts.New("connection", "log").Reads().
		Help(clitext.CmdHelpConnectionLog).
		ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
		ValueParam(connLimitParam, clitext.CmdParamConnectionLimit, false).
		Param(connGroupParam, clitext.CmdParamConnectionGroup, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(connectionLogText(ctx, messages, cliMessages, lang(), relay, store, input))
		})
}

type connectionLogGroup struct {
	Connection string            `json:"connection"`
	Calls      []json.RawMessage `json:"calls"`
	Skipped    int               `json:"skipped"`
	Truncated  bool              `json:"truncated"`
}

func connectionLogText(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, relay *relayHub, store *state.State, input contracts.Input) (string, error) {
	limit, err := connectionLogLimit(messages, input.Get(connLimitParam))
	if err != nil {
		return "", err
	}
	targets, err := connectionLogTargets(ctx, store, input)
	if err != nil {
		return "", err
	}
	groups, err := readConnectionLogGroups(relay, targets, limit)
	if err != nil {
		return "", err
	}
	if input.Bool(connGroupParam) {
		return renderGroupedConnectionLog(input.JSON, cliMessages, lang, groups)
	}
	return renderConnectionLog(input.JSON, cliMessages, lang, groups[0])
}

func connectionLogTargets(ctx context.Context, store *state.State, input contracts.Input) ([]string, error) {
	if connID := optionalConnectionOperand(input); connID != "" {
		if err := requireManage(ctx, store, connID); err != nil {
			return nil, connectionRightError{sentinel: errConnectionLogRight}
		}
		return []string{connID}, nil
	}
	if !input.Bool(connGroupParam) {
		return nil, errConnectionRefMissing
	}
	ids := managedConnectionIDs(ctx, store)
	if len(ids) == 0 {
		return nil, errConnectionLogNone
	}
	return ids, nil
}

func managedConnectionIDs(ctx context.Context, store *state.State) []string {
	var ids []string
	for _, mark := range store.SnapshotConnectionMarks() {
		if requireManage(ctx, store, mark.ID) == nil {
			ids = append(ids, mark.ID)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func readConnectionLogGroups(relay *relayHub, targets []string, limit int) ([]connectionLogGroup, error) {
	groups := make([]connectionLogGroup, 0, len(targets))
	remaining := connectionLogMaximum
	for _, connID := range targets {
		if remaining == 0 {
			hasCalls, err := journalHasCalls(relay.journalOf(), connID)
			if err != nil {
				return nil, err
			}
			skipped, err := journalSkipped(relay.journalOf(), connID)
			if err != nil {
				return nil, err
			}
			groups = append(groups, connectionLogGroup{Connection: connID, Calls: []json.RawMessage{}, Skipped: skipped, Truncated: hasCalls})
			continue
		}
		read, skipped, err := readJournal(relay.journalOf(), connID, min(limit, remaining))
		if err != nil {
			return nil, err
		}
		remaining -= len(read)
		groups = append(groups, connectionLogGroup{Connection: connID, Calls: read, Skipped: skipped})
	}
	return groups, nil
}

func renderConnectionLog(asJSON bool, cliMessages *clitext.Messages, lang i18n.Language, group connectionLogGroup) (string, error) {
	if asJSON {
		body, err := json.Marshal(group.Calls)
		return string(body), err
	}
	return renderConnectionLogText(cliMessages, lang, group), nil
}

func renderConnectionLogText(cliMessages *clitext.Messages, lang i18n.Language, group connectionLogGroup) string {
	text := replyText(cliMessages, lang).Text(clitext.HostConnectionLogEmpty, nil)
	if len(group.Calls) > 0 {
		text = formatConnectionLogRows(cliMessages, lang, group.Calls)
	}
	return withSkippedNote(text, cliMessages, lang, group.Skipped)
}

func withSkippedNote(text string, cliMessages *clitext.Messages, lang i18n.Language, skipped int) string {
	if skipped == 0 {
		return text
	}
	note := replyText(cliMessages, lang).Text(clitext.HostConnectionLogSkipped, clitext.Params{clitext.ParamCount: skipped})
	return text + "\n" + note
}

func renderGroupedConnectionLog(asJSON bool, cliMessages *clitext.Messages, lang i18n.Language, groups []connectionLogGroup) (string, error) {
	if asJSON {
		body, err := json.Marshal(groups)
		return string(body), err
	}
	sections := make([]string, 0, len(groups))
	for _, group := range groups {
		header := replyText(cliMessages, lang).Text(clitext.HostConnectionLogGroup, clitext.Params{clitext.ParamConnection: group.Connection})
		sections = append(sections, header+"\n"+renderGroupRows(cliMessages, lang, group))
	}
	return strings.Join(sections, "\n\n"), nil
}

func renderGroupRows(cliMessages *clitext.Messages, lang i18n.Language, group connectionLogGroup) string {
	if group.Truncated {
		return withSkippedNote(replyText(cliMessages, lang).Text(clitext.HostConnectionLogTruncated, nil), cliMessages, lang, group.Skipped)
	}
	return renderConnectionLogText(cliMessages, lang, group)
}

func formatConnectionLogRows(cliMessages *clitext.Messages, lang i18n.Language, records []json.RawMessage) string {
	var body strings.Builder
	for _, raw := range records {
		var call *keyproxy.Call
		if err := json.Unmarshal(raw, &call); err != nil || call == nil {
			continue
		}
		row := replyText(cliMessages, lang).Text(clitext.HostConnectionLogRow, clitext.Printable(clitext.Params{
			clitext.ParamTime:    call.Time.Format(connTimeLayout),
			clitext.ParamMethod:  call.Method,
			clitext.ParamPath:    call.Path,
			clitext.ParamStatus:  call.Status,
			clitext.ParamOutcome: string(call.Outcome),
			clitext.ParamLevel:   levelText(cliMessages, lang, call.Level),
			clitext.ParamPerson:  call.Person,
			clitext.ParamSession: call.Session,
		}))
		if call.FieldsCut {
			row += replyText(cliMessages, lang).Text(clitext.HostConnectionLogCut, nil)
		}
		body.WriteString(row + "\n")
	}
	return strings.TrimRight(body.String(), "\n")
}

func readJournal(journal *connlog.Store, connID string, limit int) ([]json.RawMessage, int, error) {
	if journal == nil {
		return []json.RawMessage{}, 0, nil
	}
	records, skipped, err := journal.Read(connID, limit)
	if err != nil {
		return nil, 0, err
	}
	if records == nil {
		return []json.RawMessage{}, skipped, nil
	}
	return records, skipped, nil
}

func levelText(cliMessages *clitext.Messages, lang i18n.Language, level contracts.Level) string {
	key, known := levelKey(level)
	if !known {
		return level.String()
	}
	return replyText(cliMessages, lang).Text(key, nil)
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

func journalHasCalls(journal *connlog.Store, connID string) (bool, error) {
	if journal == nil {
		return false, nil
	}
	return journal.HasCalls(connID)
}

func journalSkipped(journal *connlog.Store, connID string) (int, error) {
	if journal == nil {
		return 0, nil
	}
	return journal.SkippedLines(connID)
}

func connectionLogLimit(messages *hostMessages, raw string) (int, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return connectionLogDefault, nil
	}
	limit, err := strconv.Atoi(value)
	if err != nil || limit <= 0 {
		return 0, wrapHost(messages, errConnectionLimit, msgConnectionLimitInvalid, map[string]any{nameParam: escapeLine(value)})
	}
	if limit > connectionLogMaximum {
		return 0, wrapHost(messages, errConnectionLimitMaximum, msgConnectionLimitTooLarge, map[string]any{nameParam: escapeLine(value), "Max": connectionLogMaximum})
	}
	return limit, nil
}

func optionalConnectionOperand(input contracts.Input) string {
	return strings.TrimSpace(firstOf(input.Get(connRefParam), input.Rest))
}

func connectionListVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, catalog connectionCatalog) (contracts.Cmd, error) {
	return contracts.New("connection", "list").Reads().Reach(contracts.UIReachAll()).
		Help(clitext.CmdHelpConnectionList).
		Param(connSharedParam, clitext.CmdParamConnectionShared, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			if input.Bool(connSharedParam) {
				return cli.Data(listShares(ctx, cliMessages, lang(), store, input))
			}
			return cli.Data(listConnections(ctx, messages, cliMessages, lang(), store, catalog, input.JSON))
		})
}

func listConnections(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, catalog connectionCatalog, asJSON bool) (string, error) {
	entries, err := connectionsOf(messages, catalog, store)
	if err != nil {
		return "", err
	}
	rows := connectionRows(sortedConnections(entries), store.SnapshotConnectionMarks())
	if asJSON {
		withKeyHints(ctx, store, rows)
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

const (
	keyHintMinLength = 20
	keyHintTail      = 4
)

func withKeyHints(ctx context.Context, store *state.State, rows []connectionRow) {
	visible, err := keyHintViewer(ctx, store)
	if err != nil {
		slog.Warn("connection key hints skipped", "err", err)
		return
	}
	tokens := defaultConnectionTokens()
	if !tokens.present() {
		return
	}
	opened, err := vault.Open(ctx, tokens.dir)
	if err != nil {
		slog.Warn("connection key hints skipped, the vault cannot be read", "err", err)
		return
	}
	read := func(_ context.Context, name string) (string, error) { return opened.Value(name) }
	for index := range rows {
		if rows[index].Source != connectionSourceDeclared || !visible(rows[index].Owner) {
			continue
		}
		token, found, loadErr := loadConnectionToken(ctx, read, rows[index].ID)
		if loadErr != nil {
			slog.Warn("connection key hint skipped", "connection", rows[index].ID, "err", loadErr)
			continue
		}
		if found {
			rows[index].KeyHint = keyHint(token)
		}
	}
}

func keyHintViewer(ctx context.Context, store *state.State) (func(owner string) bool, error) {
	principal := principalOf(ctx)
	if principal.Session != "" {
		return func(string) bool { return false }, nil
	}
	operator, err := isOperatorPrincipal(store, principal)
	if err != nil {
		return nil, err
	}
	if operator {
		return func(string) bool { return true }, nil
	}
	person := personOf(store, principal)
	return func(owner string) bool { return person != "" && owner == person }, nil
}

func keyHint(key string) string {
	if len(key) < keyHintMinLength {
		return ""
	}
	return keyPrefixHint(key) + "…" + key[len(key)-keyHintTail:]
}

func keyPrefixHint(key string) string {
	for _, vendor := range publicKeyVendors() {
		if strings.HasPrefix(key, vendor+"-") {
			return vendor
		}
	}
	return ""
}

func publicKeyVendors() []string {
	return []string{"sk-proj", "sk-ant", "sk"}
}

func lastUsedText(cliMessages *clitext.Messages, lang i18n.Language, lastUsed *time.Time) string {
	if lastUsed == nil {
		return replyText(cliMessages, lang).Text(clitext.HostConnectionNever, nil)
	}
	return lastUsed.Format(connTimeLayout)
}

func connectionAddVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, catalog connectionCatalog, secrets secretSource, tokens connectionTokens) (contracts.Cmd, error) {
	return contracts.New("connection", "add").Access("connection", contracts.LevelWrite).
		Help(clitext.CmdHelpConnectionAdd).
		ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
		ValueParam(connOwnerParam, clitext.CmdParamConnectionOwner, false).
		Param(connDefaultParam, clitext.CmdParamConnectionDefault, false).
		Param(connTokenParam, clitext.CmdParamConnectionOAuth, false).
		Param(connSubscriptionParam, clitext.CmdParamConnectionSubscription, false).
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
		return "", wrapHost(messages, errConnectionType, msgConnectionTypeUnknown, map[string]any{nameParam: connType})
	}
	owner := strings.TrimSpace(input.Get(connOwnerParam))
	if owner == "" {
		caller, callerErr := requiredPersonOf(store, principalOf(ctx))
		if callerErr != nil {
			return "", callerErr
		}
		owner = caller
	}
	if _, found := store.FindPerson(owner); !found {
		return "", wrapHost(messages, state.ErrUnknownPerson, msgConnectionUnknownOwner, map[string]any{nameParam: owner})
	}
	if name == "" {
		name = owner
	}
	if _, err = contracts.ParseProfileName(name); err != nil {
		return "", wrapHost(messages, err, msgConnectionNameInvalid, map[string]any{nameParam: name})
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
	if input.Bool(connSubscriptionParam) {
		if err = store.SetConnectionSubscription(connID, true); err != nil {
			return "", rollbackConnection(ctx, store, connID, err)
		}
	}
	return connID, nil
}

func addConnectionWithToken(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, catalog connectionCatalog, secrets secretSource, tokens connectionTokens, input contracts.Input) (string, error) {
	if input.Bool(connSubscriptionParam) && input.Bool(connTokenParam) {
		return "", localizedHostError{text: renderText(cliMessages, lang, clitext.HostFaultConnectionAuthConflict, nil), cause: errConnectionAuthConflict}
	}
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
		return wrapHost(messages, err, msgConnectionTokenStore, map[string]any{nameParam: connID})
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

func connectionRemoveVerb(messages *hostMessages, store *state.State, catalog connectionCatalog, tokens connectionTokens, relay *relayHub) (contracts.Cmd, error) {
	return contracts.New("connection", "remove").Access("connection", contracts.LevelWrite).
		Help(clitext.CmdHelpConnectionRemove).
		ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			if err := removeConnectionWithToken(ctx, messages, store, catalog, tokens, input); err != nil {
				return contracts.Result{}, err
			}
			if connID, err := connectionIDOperand(input); err == nil {
				relay.revokeConnection(connID)
			}
			return contracts.Result{}, nil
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
	if manageErr := requireManage(ctx, store, connID); manageErr != nil {
		return manageErr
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
			return wrapHost(messages, err, msgConnectionTokenForget, map[string]any{nameParam: connID, connEntryParam: tokenVaultName(tokenPrefixOf(connID), connID)})
		}
	}
	return nil
}

func connectionDefaultVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, catalog connectionCatalog) (contracts.Cmd, error) {
	return contracts.New("connection", "default").Access("connection", contracts.LevelWrite).
		Help(clitext.CmdHelpConnectionDefault).
		ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(defaultConnection(ctx, messages, cliMessages, lang(), store, catalog, in))
		})
}

func defaultConnection(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, catalog connectionCatalog, input contracts.Input) (string, error) {
	connID, err := connectionIDOperand(input)
	if err != nil {
		return "", err
	}
	if manageErr := requireManage(ctx, store, connID); manageErr != nil {
		return "", manageErr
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
		return wrapHost(messages, err, msgConnectionUnknown, params)
	case errors.Is(err, state.ErrConnectionExists):
		return wrapHost(messages, err, msgConnectionExists, params)
	}
	if inUse, ok := errors.AsType[*state.ConnectionInUseError](err); ok {
		return wrapHost(messages, err, msgConnectionInUse, map[string]any{nameParam: connID, sessionParam: inUse.Session})
	}
	return err
}
