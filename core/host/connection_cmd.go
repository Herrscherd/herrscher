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
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connlog"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	connRefParam          = "ref"
	connOwnerParam        = "owner"
	connDefaultParam      = "default"
	connSubscriptionParam = "subscription"
	connTokenParam        = "token"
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
	return cliMessages.For(lang).Text(clitext.HostConnectionRevoked, clitext.Params{clitext.ParamCount: ended}), nil
}

type connectionLogGroup struct {
	Connection string            `json:"connection"`
	Calls      []json.RawMessage `json:"calls"`
	Skipped    int               `json:"skipped"`
	Truncated  bool              `json:"truncated"`
}

func connectionLogText(ctx context.Context, messages *clitext.Messages, relay *relayHub, store *state.State, input contracts.Input) (contracts.Result, error) {
	limit, err := connectionLogLimit(messages, input.Get(connLimitParam))
	if err != nil {
		return contracts.Result{}, err
	}
	targets, err := connectionLogTargets(ctx, store, input)
	if err != nil {
		return contracts.Result{}, err
	}
	groups, err := readConnectionLogGroups(relay, targets, limit)
	if err != nil {
		return contracts.Result{}, err
	}
	if input.Bool(connGroupParam) {
		return contracts.DataResult(connectionLogGroups(groups)), nil
	}
	return contracts.DataResult(connectionLogCalls{group: groups[0]}), nil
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

type connectionLogCalls struct {
	group connectionLogGroup
}

func (log connectionLogCalls) MarshalJSON() ([]byte, error) {
	return json.Marshal(log.group.Calls)
}

func (log connectionLogCalls) RenderText(cliMessages *clitext.Messages, lang i18n.Language) (string, error) {
	return renderConnectionLogText(cliMessages, lang, log.group), nil
}

func renderConnectionLogText(cliMessages *clitext.Messages, lang i18n.Language, group connectionLogGroup) string {
	text := cliMessages.For(lang).Text(clitext.HostConnectionLogEmpty, nil)
	if len(group.Calls) > 0 {
		text = formatConnectionLogRows(cliMessages, lang, group.Calls)
	}
	return withSkippedNote(text, cliMessages, lang, group.Skipped)
}

func withSkippedNote(text string, cliMessages *clitext.Messages, lang i18n.Language, skipped int) string {
	if skipped == 0 {
		return text
	}
	note := cliMessages.For(lang).Text(clitext.HostConnectionLogSkipped, clitext.Params{clitext.ParamCount: skipped})
	return text + "\n" + note
}

type connectionLogGroups []connectionLogGroup

func (groups connectionLogGroups) RenderText(cliMessages *clitext.Messages, lang i18n.Language) (string, error) {
	sections := make([]string, 0, len(groups))
	for _, group := range groups {
		header := cliMessages.For(lang).Text(clitext.HostConnectionLogGroup, clitext.Params{clitext.ParamConnection: group.Connection})
		sections = append(sections, header+"\n"+renderGroupRows(cliMessages, lang, group))
	}
	return strings.Join(sections, "\n\n"), nil
}

func renderGroupRows(cliMessages *clitext.Messages, lang i18n.Language, group connectionLogGroup) string {
	if group.Truncated {
		return withSkippedNote(cliMessages.For(lang).Text(clitext.HostConnectionLogTruncated, nil), cliMessages, lang, group.Skipped)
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
		row := cliMessages.For(lang).Text(clitext.HostConnectionLogRow, clitext.Printable(clitext.Params{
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
			row += cliMessages.For(lang).Text(clitext.HostConnectionLogCut, nil)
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
	return cliMessages.For(lang).Text(key, nil)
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

func connectionLogLimit(messages *clitext.Messages, raw string) (int, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return connectionLogDefault, nil
	}
	limit, err := strconv.Atoi(value)
	if err != nil || limit <= 0 {
		return 0, messages.CausedFailure(i18n.English, errConnectionLimit, clitext.ConnectionLimitInvalid, map[string]any{clitext.ParamName: escapeLine(value)})
	}
	if limit > connectionLogMaximum {
		return 0, messages.CausedFailure(i18n.English, errConnectionLimitMaximum, clitext.ConnectionLimitTooLarge, map[string]any{clitext.ParamName: escapeLine(value), "Max": connectionLogMaximum})
	}
	return limit, nil
}

func optionalConnectionOperand(input contracts.Input) string {
	return strings.TrimSpace(firstOf(input.Get(connRefParam), input.Rest))
}

func listConnections(ctx context.Context, messages *clitext.Messages, store *state.State, catalog connectionCatalog, withHints bool) (contracts.Result, error) {
	entries, err := connectionsOf(messages, catalog, store)
	if err != nil {
		return contracts.Result{}, err
	}
	rows := connectionRows(sortedConnections(entries), store.SnapshotConnectionMarks())
	if withHints {
		withKeyHints(ctx, store, rows)
	}
	return contracts.DataResult(connectionListing(rows)), nil
}

type connectionListing []connectionRow

func (rows connectionListing) RenderText(cliMessages *clitext.Messages, lang i18n.Language) (string, error) {
	if len(rows) == 0 {
		return cliMessages.For(lang).Text(clitext.HostConnectionListEmpty, nil), nil
	}
	var body strings.Builder
	for _, row := range rows {
		line := cliMessages.For(lang).Text(clitext.HostConnectionRow, clitext.Params{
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
	principal := authz.PrincipalFrom(ctx)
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
		return cliMessages.For(lang).Text(clitext.HostConnectionNever, nil)
	}
	return lastUsed.Format(connTimeLayout)
}

func addConnection(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, catalog connectionCatalog, input contracts.Input) (string, error) {
	connID, err := declareConnection(ctx, messages, store, catalog, input)
	if err != nil {
		return "", err
	}
	return cliMessages.For(lang).Text(clitext.HostConnectionAdded, clitext.Params{clitext.ParamID: connID}), nil
}

func declareConnection(ctx context.Context, messages *clitext.Messages, store *state.State, catalog connectionCatalog, input contracts.Input) (string, error) {
	ref, err := connectionIDOperand(input)
	if err != nil {
		return "", err
	}
	connType, name, _ := strings.Cut(ref, ":")
	if !declarableType(connType, catalog.families) {
		return "", messages.CausedFailure(i18n.English, errConnectionType, clitext.ConnectionTypeUnknown, map[string]any{clitext.ParamName: connType})
	}
	owner := strings.TrimSpace(input.Get(connOwnerParam))
	if owner == "" {
		caller, callerErr := requiredPersonOf(store, authz.PrincipalFrom(ctx))
		if callerErr != nil {
			return "", callerErr
		}
		owner = caller
	}
	if _, found := store.FindPerson(owner); !found {
		return "", messages.CausedFailure(i18n.English, state.ErrUnknownPerson, clitext.ConnectionUnknownOwner, map[string]any{clitext.ParamName: owner})
	}
	if name == "" {
		name = owner
	}
	if _, err = contracts.ParseProfileName(name); err != nil {
		return "", messages.CausedFailure(i18n.English, err, clitext.ConnectionNameInvalid, map[string]any{clitext.ParamName: name})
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

func addConnectionWithToken(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, catalog connectionCatalog, secrets secretSource, tokens connectionTokens, input contracts.Input) (string, error) {
	if input.Bool(connSubscriptionParam) && input.Bool(connTokenParam) {
		return "", localizedHostError{text: cliMessages.Line(lang, clitext.HostFaultConnectionAuthConflict, nil), cause: errConnectionAuthConflict}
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
	return cliMessages.For(lang).Text(clitext.HostConnectionAdded, clitext.Params{clitext.ParamID: connID}), nil
}

func storeConnectionToken(ctx context.Context, messages *clitext.Messages, store *state.State, tokens connectionTokens, connID, token string) error {
	unlock, err := lockConnectionIDs(ctx, store.Path())
	if err != nil {
		return err
	}
	defer unlock()
	if !store.HasDeclaredConnection(connID) {
		return connectionStoreError(messages, state.ErrConnectionUnknown, connID)
	}
	if err = tokens.store(ctx, connID, token); err != nil {
		return messages.CausedFailure(i18n.English, err, clitext.ConnectionTokenStore, map[string]any{clitext.ParamName: connID})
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

func removeConnection(messages *clitext.Messages, store *state.State, catalog connectionCatalog, input contracts.Input) error {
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

func removeConnectionWithToken(ctx context.Context, messages *clitext.Messages, store *state.State, catalog connectionCatalog, tokens connectionTokens, input contracts.Input) error {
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
			return messages.CausedFailure(i18n.English, err, clitext.ConnectionTokenForget, map[string]any{clitext.ParamName: connID, clitext.ParamEntry: tokenVaultName(tokenPrefixOf(connID), connID)})
		}
	}
	return nil
}

func defaultConnection(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, catalog connectionCatalog, input contracts.Input) (string, error) {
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
	return cliMessages.For(lang).Text(clitext.HostConnectionDefault, clitext.Params{clitext.ParamID: connID}), nil
}

func connectionIDOperand(input contracts.Input) (string, error) {
	connID := strings.TrimSpace(firstOf(input.Get(connRefParam), input.Rest))
	if connID == "" {
		return "", errConnectionRefMissing
	}
	return connID, nil
}

func connectionStoreError(messages *clitext.Messages, err error, connID string) error {
	if err == nil {
		return nil
	}
	params := map[string]any{clitext.ParamName: connID}
	switch {
	case errors.Is(err, state.ErrConnectionUnknown):
		return messages.CausedFailure(i18n.English, err, clitext.ConnectionUnknown, params)
	case errors.Is(err, state.ErrConnectionExists):
		return messages.CausedFailure(i18n.English, err, clitext.ConnectionExists, params)
	}
	if inUse, ok := errors.AsType[*state.ConnectionInUseError](err); ok {
		return messages.CausedFailure(i18n.English, err, clitext.ConnectionInUse, map[string]any{clitext.ParamName: connID, clitext.ParamSession: inUse.Session})
	}
	return err
}
