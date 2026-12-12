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
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	connAgentParam   = "agent"
	connProjectParam = "project"
	connAccessParam  = "access"
	connScopeParam   = "scope"
	connOnceParam    = "once"
	connAlwaysParam  = "always"
	connSharedParam  = "shared"
)

var (
	errConnectionRight       = errors.New("herrscher: this verb needs the Gérer right on the connection: its owner, a holder of the " + string(contracts.LevelAdmin) + " level, or the super admin")
	errConnectionShareTarget = errors.New("herrscher: a share names one target: a person, --agent or --project")
	errConnectionShareLevel  = errors.New("herrscher: unknown level; the levels are lire, écrire, envoyer and " + string(contracts.LevelAdmin))
)

func requireManage(ctx context.Context, store *state.State, connID string) error {
	principal := principalOf(ctx)
	if authz.RoleOf(principal, store.RoleNames()) == authz.RoleOwner {
		return nil
	}
	person := personOf(store, principal)
	if person == "" {
		return errConnectionRight
	}
	if store.ConnectionOwner(connID) == person {
		return nil
	}
	if share, found := store.ShareOf(connID, person); found && contracts.Level(share.Level) == contracts.LevelAdmin {
		return nil
	}
	return errConnectionRight
}

func grantorOf(ctx context.Context, store *state.State) string {
	principal := principalOf(ctx)
	if person := personOf(store, principal); person != "" {
		return person
	}
	return state.LocalPersonID
}

type shareTarget struct {
	kind   string
	target string
}

func shareTargetOf(input contracts.Input) (shareTarget, error) {
	var targets []shareTarget
	if agent := strings.TrimSpace(input.Get(connAgentParam)); agent != "" {
		targets = append(targets, shareTarget{state.ShareToAgent, agent})
	}
	if project := strings.TrimSpace(input.Get(connProjectParam)); project != "" {
		targets = append(targets, shareTarget{state.ShareToProject, project})
	}
	if len(input.Rest) > 1 {
		if person := strings.TrimSpace(input.Rest[1]); person != "" {
			targets = append(targets, shareTarget{state.ShareToPerson, person})
		}
	}
	if len(targets) != 1 {
		return shareTarget{}, errConnectionShareTarget
	}
	return targets[0], nil
}

func shareLevelOf(input contracts.Input) (contracts.Level, error) {
	raw := strings.TrimSpace(input.Get(connAccessParam))
	if raw == "" {
		return contracts.LevelRead, nil
	}
	switch level := contracts.Level(raw); level {
	case contracts.LevelRead, contracts.LevelWrite, contracts.LevelSend, contracts.LevelAdmin:
		return level, nil
	default:
		return "", errConnectionShareLevel
	}
}

func connectionOperands(input contracts.Input) (string, error) {
	if len(input.Rest) == 0 || strings.TrimSpace(input.Rest[0]) == "" {
		return "", errConnectionRefMissing
	}
	return strings.TrimSpace(input.Rest[0]), nil
}

func connectionShareVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, catalog connectionCatalog) contracts.Cmd {
	return contracts.New("connection", "share").
		Help(clitext.CmdHelpConnectionShare).
		ValueParam(connAgentParam, clitext.CmdParamConnectionAgent, false).
		ValueParam(connProjectParam, clitext.CmdParamConnectionProject, false).
		ValueParam(connAccessParam, clitext.CmdParamConnectionAccess, false).
		ValueParam(connScopeParam, clitext.CmdParamConnectionScope, false).
		Param(connOnceParam, clitext.CmdParamConnectionOnce, false).
		Param(connAlwaysParam, clitext.CmdParamConnectionAlways, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(shareConnection(ctx, messages, cliMessages, lang(), store, catalog, input))
		})
}

func shareConnection(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, catalog connectionCatalog, input contracts.Input) (string, error) {
	connID, err := connectionOperands(input)
	if err != nil {
		return "", err
	}
	if manageErr := requireManage(ctx, store, connID); manageErr != nil {
		return "", manageErr
	}
	target, err := shareTargetOf(input)
	if err != nil {
		return "", err
	}
	level, err := shareLevelOf(input)
	if err != nil {
		return "", err
	}
	share := state.Share{
		Connection: connID,
		Kind:       target.kind,
		Target:     target.target,
		Level:      string(level),
		Scope:      strings.TrimSpace(input.Get(connScopeParam)),
		Origin:     state.ShareOriginCommand,
		GrantedBy:  grantorOf(ctx, store),
		CreatedAt:  time.Now(),
	}
	live := catalog.liveness(messages)
	if input.Bool(connOnceParam) {
		if err := store.CheckShare(share, live); err != nil {
			return "", connectionStoreError(messages, err, connID)
		}
		return replyText(cliMessages, lang).Text(clitext.HostConnectionShareOnce, clitext.Params{clitext.ParamLevel: string(level)}), nil
	}
	if err := store.PutShare(share, live); err != nil {
		return "", connectionStoreError(messages, err, connID)
	}
	id := state.ShareID(connID, target.kind, target.target)
	return replyText(cliMessages, lang).Text(clitext.HostConnectionShareAdded, clitext.Params{clitext.ParamID: id, clitext.ParamLevel: string(level)}), nil
}

func connectionUnshareVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New("connection", "unshare").
		Help(clitext.CmdHelpConnectionUnshare).
		ValueParam(connAgentParam, clitext.CmdParamConnectionAgent, false).
		ValueParam(connProjectParam, clitext.CmdParamConnectionProject, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(unshareConnection(ctx, cliMessages, lang(), store, input))
		})
}

func unshareConnection(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, input contracts.Input) (string, error) {
	connID, err := connectionOperands(input)
	if err != nil {
		return "", err
	}
	if manageErr := requireManage(ctx, store, connID); manageErr != nil {
		return "", manageErr
	}
	target, err := shareTargetOf(input)
	if err != nil {
		return "", err
	}
	shareID := state.ShareID(connID, target.kind, target.target)
	if removeErr := store.RemoveShare(shareID); removeErr != nil {
		return "", removeErr
	}
	return replyText(cliMessages, lang).Text(clitext.HostConnectionShareRemoved, clitext.Params{clitext.ParamID: shareID}), nil
}

func listShares(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, input contracts.Input) (string, error) {
	connID := ""
	if len(input.Rest) > 0 {
		connID = strings.TrimSpace(input.Rest[0])
	}
	visible := visibleShares(ctx, store)
	var shares []state.Share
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
			clitext.ParamScope:     share.Scope,
			clitext.ParamOrigin:    share.Origin,
			clitext.ParamGrantedBy: share.GrantedBy,
			clitext.ParamCreated:   share.CreatedAt.Format(connTimeLayout),
			clitext.ParamLastUsed:  lastUsedText(cliMessages, lang, share.LastUsed),
		}) + "\n")
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

func visibleShares(ctx context.Context, store *state.State) func(connID string) bool {
	principal := principalOf(ctx)
	if authz.RoleOf(principal, store.RoleNames()) == authz.RoleOwner {
		return func(string) bool { return true }
	}
	person := personOf(store, principal)
	return func(connID string) bool {
		if person == "" {
			return false
		}
		if store.ConnectionOwner(connID) == person {
			return true
		}
		share, found := store.ShareOf(connID, person)
		return found && contracts.Level(share.Level) == contracts.LevelAdmin
	}
}
