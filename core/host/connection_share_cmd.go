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
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	connAccessParam = "access"
	connSharedParam = "shared"
)

var (
	errConnectionRight       = localized.NewSentinel(clitext.HostFaultConnectionRight, "herrscher: this verb needs the manage right on the connection: its owner, a holder of the "+contracts.LevelAdmin.String()+" level, or the super admin")
	errConnectionShareTarget = localized.NewSentinel(clitext.HostFaultConnectionShareTarget, "herrscher: a share names one person by identifier")
	errConnectionShareLevel  = localized.NewSentinel(clitext.HostFaultConnectionLevelUnknown, "herrscher: unknown level")
)

type connectionRightError struct {
	sentinel error
}

func (e connectionRightError) Error() string {
	return e.sentinel.Error()
}

func (e connectionRightError) Unwrap() error {
	return e.sentinel
}

func (h *hub) connectionRightRefusal(ctx context.Context, err error) error {
	return localizedConnectionRight(h.cliMessages, clitext.CallerLanguage(ctx, h.textLanguage()), err)
}

func localizedConnectionRight(messages *clitext.Messages, lang i18n.Language, err error) error {
	return refuseConnectionRight(err, func(key clitext.Key) (string, error) {
		return messages.Text(i18n.Resolve(lang), key, nil)
	})
}

func refuseConnectionRight(err error, text func(clitext.Key) (string, error)) error {
	refusal, found := errors.AsType[connectionRightError](err)
	if !found {
		return err
	}
	reason := refusal.Error()
	for _, sentinel := range localized.Sentinels(refusal) {
		if phrase, textErr := text(sentinel.Key()); textErr == nil {
			reason = phrase
			break
		}
	}
	return refusedAccessError{notice: contracts.AccessRefused(reason), cause: err}
}

func connectionLevels() []contracts.Level {
	return []contracts.Level{contracts.LevelRead, contracts.LevelWrite, contracts.LevelSend, contracts.LevelAdmin}
}

func connectionLevelNames() []string {
	levels := connectionLevels()
	names := make([]string, 0, len(levels))
	for _, level := range levels {
		names = append(names, level.String())
	}
	return names
}

func requireManage(ctx context.Context, store *state.State, connID string) error {
	principal := principalOf(ctx)
	owner, err := isOwner(principal, store)
	if err != nil {
		return err
	}
	if owner {
		return nil
	}
	person := personOf(store, principal)
	if person == "" {
		return connectionRightError{sentinel: errConnectionRight}
	}
	if managesConnection(store.RightOn(connID, person)) {
		return nil
	}
	return connectionRightError{sentinel: errConnectionRight}
}

func managePermit(ctx context.Context, store *state.State) (string, func(state.Right) bool, error) {
	principal := principalOf(ctx)
	owner, err := isOwner(principal, store)
	if err != nil {
		return "", nil, err
	}
	if owner {
		return "", func(state.Right) bool { return true }, nil
	}
	person := personOf(store, principal)
	return person, func(right state.Right) bool { return person != "" && managesConnection(right) }, nil
}

func managesConnection(right state.Right) bool {
	if right.Manages {
		return true
	}
	if !right.Shared {
		return false
	}
	level, err := contracts.ParseLevel(right.Share.Level)
	return err == nil && level == contracts.LevelAdmin
}

func requireRevoke(ctx context.Context, store *state.State, connID, session string) error {
	if connID != "" {
		return requireManage(ctx, store, connID)
	}
	principal := principalOf(ctx)
	owner, err := isOwner(principal, store)
	if err != nil {
		return err
	}
	if owner {
		return nil
	}
	person := personOf(store, principal)
	if person != "" && store.PersonOfSession(session) == person {
		return nil
	}
	return connectionRightError{sentinel: errConnectionRight}
}

func grantorOf(ctx context.Context, store *state.State) (string, error) {
	return requiredPersonOf(store, principalOf(ctx))
}

const shareArgCount = 2

func sharePersonOf(input contracts.Input) (string, error) {
	if len(input.Rest) != shareArgCount {
		return "", errConnectionShareTarget
	}
	person := strings.TrimSpace(input.Rest[1])
	if person == "" {
		return "", errConnectionShareTarget
	}
	return person, nil
}

func shareLevelOf(cliMessages *clitext.Messages, input contracts.Input) (contracts.Level, error) {
	raw := strings.TrimSpace(input.Get(connAccessParam))
	if raw == "" {
		return contracts.LevelRead, nil
	}
	level, err := contracts.ParseLevel(raw)
	if err != nil {
		return 0, &cliKeyError{messages: cliMessages, key: clitext.HostFaultConnectionShareLevel, params: clitext.Params{clitext.ParamChoices: clitext.Choices(connectionLevelNames())}, cause: errConnectionShareLevel}
	}
	return level, nil
}

func connectionOperands(input contracts.Input) (string, error) {
	if len(input.Rest) == 0 || strings.TrimSpace(input.Rest[0]) == "" {
		return "", errConnectionRefMissing
	}
	return strings.TrimSpace(input.Rest[0]), nil
}

func connectionShareVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, catalog connectionCatalog, relay *relayHub) (contracts.Cmd, error) {
	return contracts.New("connection", "share").Access("connection", contracts.LevelWrite).
		Help(clitext.CmdHelpConnectionShare).
		ValueParam(connAccessParam, clitext.CmdParamConnectionAccess, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(shareConnection(ctx, messages, cliMessages, lang(), store, catalog, relay, input))
		})
}

func shareConnection(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, catalog connectionCatalog, relay *relayHub, input contracts.Input) (string, error) {
	connID, err := connectionOperands(input)
	if err != nil {
		return "", err
	}
	actor, permit, err := managePermit(ctx, store)
	if err != nil {
		return "", err
	}
	person, err := sharePersonOf(input)
	if err != nil {
		return "", err
	}
	level, err := shareLevelOf(cliMessages, input)
	if err != nil {
		return "", err
	}
	grantor, err := grantorOf(ctx, store)
	if err != nil {
		return "", err
	}
	share := state.Share{
		Connection: connID,
		Kind:       state.ShareToPerson,
		Target:     person,
		Level:      level.String(),
		Origin:     state.ShareOriginCommand,
		GrantedBy:  grantor,
		CreatedAt:  time.Now(),
	}
	previous, held := store.ShareOf(connID, person)
	if err := store.PutShareWhen(share, catalog.liveness(messages), actor, permit); err != nil {
		if errors.Is(err, state.ErrSharePermission) {
			return "", connectionRightError{sentinel: errConnectionRight}
		}
		return "", connectionStoreError(messages, err, connID)
	}
	if held && previous.Level != share.Level {
		relay.revokePerson(connID, person)
	}
	id := state.ShareID(connID, state.ShareToPerson, person)
	return replyText(cliMessages, lang).Text(clitext.HostConnectionShareAdded, clitext.Params{clitext.ParamID: id, clitext.ParamLevel: level.String()}), nil
}

func connectionUnshareVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State, relay *relayHub) (contracts.Cmd, error) {
	return contracts.New("connection", "unshare").Access("connection", contracts.LevelWrite).
		Help(clitext.CmdHelpConnectionUnshare).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(unshareConnection(ctx, cliMessages, lang(), store, relay, input))
		})
}

func unshareConnection(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, relay *relayHub, input contracts.Input) (string, error) {
	connID, err := connectionOperands(input)
	if err != nil {
		return "", err
	}
	if manageErr := requireManage(ctx, store, connID); manageErr != nil {
		return "", manageErr
	}
	person, err := sharePersonOf(input)
	if err != nil {
		return "", err
	}
	shareID := state.ShareID(connID, state.ShareToPerson, person)
	if removeErr := store.RemoveShare(shareID); removeErr != nil {
		return "", removeErr
	}
	ended := relay.revokePerson(connID, person)
	return replyText(cliMessages, lang).Text(clitext.HostConnectionShareRemoved, clitext.Params{clitext.ParamID: shareID, clitext.ParamCount: ended}), nil
}

func listShares(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, input contracts.Input) (string, error) {
	connID := ""
	if len(input.Rest) > 0 {
		connID = strings.TrimSpace(input.Rest[0])
	}
	visible, err := visibleShares(ctx, store)
	if err != nil {
		return "", err
	}
	shares := []state.Share{}
	snapshot := store.SnapshotShares()
	for idx := range snapshot {
		share := &snapshot[idx]
		if connID != "" && share.Connection != connID {
			continue
		}
		if visible(share.Connection) {
			shares = append(shares, *share)
		}
	}
	if input.JSON {
		body, err := json.Marshal(shares)
		return string(body), err
	}
	if len(shares) == 0 {
		return replyText(cliMessages, lang).Text(clitext.HostConnectionShareListEmpty, nil), nil
	}
	var body strings.Builder
	for idx := range shares {
		share := &shares[idx]
		body.WriteString(replyText(cliMessages, lang).Text(clitext.HostConnectionShareRow, clitext.Params{
			clitext.ParamID:        share.Connection,
			clitext.ParamTarget:    share.Kind + ":" + share.Target,
			clitext.ParamLevel:     share.Level,
			clitext.ParamOrigin:    share.Origin,
			clitext.ParamGrantedBy: share.GrantedBy,
			clitext.ParamCreated:   share.CreatedAt.Format(connTimeLayout),
			clitext.ParamLastUsed:  lastUsedText(cliMessages, lang, share.LastUsed),
		}) + "\n")
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

func visibleShares(ctx context.Context, store *state.State) (func(connID string) bool, error) {
	principal := principalOf(ctx)
	owner, err := isOwner(principal, store)
	if err != nil {
		return nil, err
	}
	if owner {
		return func(string) bool { return true }, nil
	}
	person := personOf(store, principal)
	return func(connID string) bool {
		if person == "" {
			return false
		}
		return managesConnection(store.RightOn(connID, person))
	}, nil
}
