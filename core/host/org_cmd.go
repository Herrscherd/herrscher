package host

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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
	nsOrg           = "org"
	verbOrgInvite   = "invite"
	verbOrgJoin     = "join"
	verbOrgMembers  = "members"
	verbOrgLeave    = "leave"
	verbOrgRemove   = "remove"
	verbConnMove    = "move"
	orgRoleParam    = "role"
	orgToParam      = "to"
	orgInviteTTL    = 24 * time.Hour
	orgTokenBytes   = 32
	orgRoleAdminArg = "admin"
	orgRoleMemberFR = "membre"
	orgRoleMemberEN = "member"
)

var (
	errOrgOperand          = clitext.NewSentinel(clitext.HostFaultOrgOperand, "herrscher: an organisation operand is missing or malformed")
	errOrgRoleWord         = clitext.NewSentinel(clitext.HostFaultOrgRoleWord, "herrscher: the organisation role is neither admin nor membre")
	errOrgTargetWrong      = clitext.NewSentinel(clitext.HostFaultOrgTargetWrong, "herrscher: the move target is an organisation written org:<name>")
	errOrgMemberOperand    = clitext.NewSentinel(clitext.HostFaultOrgMemberOperand, "herrscher: name the member to remove, by identifier, after the organisation")
	errConnectionMoveRight = clitext.NewSentinel(clitext.HostFaultConnectionMove, "herrscher: moving a connection needs its owner, or an admin of the organisation that owns it: a share never moves one")
)

func addOrgCommands(reg *cli.Registry, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, source *usageSource, relay *relayHub) error {
	return addVerbs(reg,
		orgCreateVerb(messages, cliMessages, lang, store),
		orgInviteVerb(messages, cliMessages, lang, store),
		orgJoinVerb(messages, cliMessages, lang, store),
		orgMembersVerb(messages, cliMessages, lang, store),
		orgLeaveVerb(messages, cliMessages, lang, store, relay),
		orgRemoveVerb(messages, cliMessages, lang, store, relay),
		connectionMoveVerb(messages, cliMessages, lang, store, relay),
		orgUsageVerb(messages, cliMessages, lang, store, source),
	)
}

func orgCreateVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New(nsOrg, verbCreate).
		Help(clitext.CmdHelpOrgCreate).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(createOrg(ctx, messages, cliMessages, lang(), store, in))
		})
}

func createOrg(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, in contracts.Input) (string, error) {
	name, err := orgNameOf(messages, in)
	if err != nil {
		return "", err
	}
	person, err := actingPerson(ctx, messages, store)
	if err != nil {
		return "", err
	}
	if err := store.CreateOrg(name, person); err != nil {
		return "", orgStoreError(messages, err, name, person)
	}
	return replyText(cliMessages, lang).Text(clitext.HostOrgCreated, clitext.Params{clitext.ParamName: name}), nil
}

func orgInviteVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New(nsOrg, verbOrgInvite).
		Help(clitext.CmdHelpOrgInvite).
		ValueParam(orgRoleParam, clitext.CmdParamOrgRole, false).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(inviteToOrg(ctx, messages, cliMessages, lang(), store, in))
		})
}

func inviteToOrg(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, input contracts.Input) (string, error) {
	name, err := orgNameOf(messages, input)
	if err != nil {
		return "", err
	}
	role, err := orgRoleOf(messages, input.Get(orgRoleParam))
	if err != nil {
		return "", err
	}
	person, err := actingPerson(ctx, messages, store)
	if err != nil {
		return "", err
	}
	if roleErr := store.RequireOrgRole(name, person, state.OrgRoleAdmin); roleErr != nil {
		return "", orgStoreError(messages, roleErr, name, person)
	}
	token, err := newInviteToken()
	if err != nil {
		return "", err
	}
	now := time.Now()
	expires := now.Add(orgInviteTTL)
	if err := store.IssueInvite(name, role, person, state.InviteDigest(token), expires, now); err != nil {
		return "", orgStoreError(messages, err, name, person)
	}
	reply := replyText(cliMessages, lang)
	return reply.Text(clitext.HostOrgInvited, clitext.Params{
		clitext.ParamName:    name,
		clitext.ParamRole:    string(role),
		clitext.ParamExpires: expires.Format(connTimeLayout),
		clitext.ParamToken:   token,
	}) + "\n" + reply.Text(clitext.HostOrgInviteWarning, nil), nil
}

func orgJoinVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New(nsOrg, verbOrgJoin).
		Help(clitext.CmdHelpOrgJoin).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(joinOrg(ctx, messages, cliMessages, lang(), store, in))
		})
}

func joinOrg(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, in contracts.Input) (string, error) {
	token := strings.TrimSpace(firstOperand(in))
	if token == "" {
		return "", wrapHost(messages, errOrgOperand, "org.token_missing", nil)
	}
	person, err := actingPerson(ctx, messages, store)
	if err != nil {
		return "", err
	}
	org, role, err := store.AcceptInvite(state.InviteDigest(token), person, time.Now())
	if err != nil {
		return "", orgStoreError(messages, err, "", person)
	}
	return replyText(cliMessages, lang).Text(clitext.HostOrgJoined, clitext.Params{clitext.ParamName: org.Name, clitext.ParamRole: string(role)}), nil
}

func orgMembersVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New(nsOrg, verbOrgMembers).Reads().
		Help(clitext.CmdHelpOrgMembers).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(listOrgMembers(ctx, messages, cliMessages, lang(), store, in))
		})
}

func listOrgMembers(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, input contracts.Input) (string, error) {
	name, err := orgNameOf(messages, input)
	if err != nil {
		return "", err
	}
	person, err := actingPerson(ctx, messages, store)
	if err != nil {
		return "", err
	}
	if err := store.RequireOrgRole(name, person, state.OrgRoleMember); err != nil {
		return "", orgStoreError(messages, err, name, person)
	}
	org, _ := store.FindOrg(name)
	if input.JSON {
		body, marshalErr := json.Marshal(org.Members)
		return string(body), marshalErr
	}
	rows := make([]string, 0, len(org.Members))
	for _, member := range org.Members {
		rows = append(rows, replyText(cliMessages, lang).Text(clitext.HostOrgMemberRow, clitext.Params{clitext.ParamPerson: member.Person, clitext.ParamRole: string(member.Role)}))
	}
	return strings.Join(rows, "\n"), nil
}

func orgLeaveVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, relay *relayHub) contracts.Cmd {
	return contracts.New(nsOrg, verbOrgLeave).
		Help(clitext.CmdHelpOrgLeave).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(leaveOrg(ctx, messages, cliMessages, lang(), store, relay, in))
		})
}

func leaveOrg(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, relay *relayHub, input contracts.Input) (string, error) {
	name, err := orgNameOf(messages, input)
	if err != nil {
		return "", err
	}
	person, err := actingPerson(ctx, messages, store)
	if err != nil {
		return "", err
	}
	if err := store.LeaveOrg(name, person); err != nil {
		return "", orgStoreError(messages, err, name, person)
	}
	revokeOrgLeases(relay, store, name, person)
	return replyText(cliMessages, lang).Text(clitext.HostOrgLeft, clitext.Params{clitext.ParamName: name}), nil
}

func orgRemoveVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, relay *relayHub) contracts.Cmd {
	return contracts.New(nsOrg, verbOrgRemove).
		Help(clitext.CmdHelpOrgRemove).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(removeOrgMember(ctx, messages, cliMessages, lang(), store, relay, in))
		})
}

func removeOrgMember(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, relay *relayHub, input contracts.Input) (string, error) {
	name, err := orgNameOf(messages, input)
	if err != nil {
		return "", err
	}
	member, err := orgMemberOperand(input)
	if err != nil {
		return "", wrapHost(messages, err, "org.member_missing", nil)
	}
	actor, err := actingPerson(ctx, messages, store)
	if err != nil {
		return "", err
	}
	if roleErr := store.RequireOrgRole(name, actor, state.OrgRoleAdmin); roleErr != nil {
		return "", orgStoreError(messages, roleErr, name, actor)
	}
	if removeErr := store.RemoveOrgMember(name, member); removeErr != nil {
		return "", orgStoreError(messages, removeErr, name, member)
	}
	revokeOrgLeases(relay, store, name, member)
	return replyText(cliMessages, lang).Text(clitext.HostOrgMemberRemoved, clitext.Params{clitext.ParamName: name, clitext.ParamPerson: member}), nil
}

func orgMemberOperand(input contracts.Input) (string, error) {
	if len(input.Rest) < 2 || strings.TrimSpace(input.Rest[1]) == "" {
		return "", errOrgMemberOperand
	}
	return strings.TrimSpace(input.Rest[1]), nil
}

func revokeOrgLeases(relay *relayHub, store *state.State, org, person string) {
	for connID := range orgConnectionIDs(store, org) {
		relay.revokePerson(connID, person)
	}
}

func requireMove(ctx context.Context, store *state.State, connID string) error {
	if authz.RoleOf(principalOf(ctx), store.RoleNames()) == authz.RoleOwner {
		return nil
	}
	person := personOf(store, principalOf(ctx))
	if person == "" || !store.RightOn(connID, person).Manages {
		return errConnectionMoveRight
	}
	return nil
}

func connectionMoveVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, relay *relayHub) contracts.Cmd {
	return contracts.New(nsConnection, verbConnMove).
		Help(clitext.CmdHelpConnectionMove).
		ValueParam(orgToParam, clitext.CmdParamConnectionTo, false).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(moveConnection(ctx, messages, cliMessages, lang(), store, relay, in))
		})
}

func moveConnection(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, relay *relayHub, input contracts.Input) (string, error) {
	connID, err := connectionOperands(input)
	if err != nil {
		return "", err
	}
	org, err := orgTargetOf(messages, input.Get(orgToParam))
	if err != nil {
		return "", err
	}
	if moveErr := requireMove(ctx, store, connID); moveErr != nil {
		return "", moveErr
	}
	person, err := actingPerson(ctx, messages, store)
	if err != nil {
		return "", err
	}
	if roleErr := store.RequireOrgRole(org, person, state.OrgRoleAdmin); roleErr != nil {
		return "", orgStoreError(messages, roleErr, org, person)
	}
	if err = store.MoveConnectionToOrg(connID, org); err != nil {
		if errors.Is(err, state.ErrConnectionAlreadyInOrg) {
			return "", wrapHost(messages, err, "org.connection_in_org", map[string]any{"ID": connID, nameParam: org})
		}
		return "", connectionStoreError(messages, err, connID)
	}
	relay.revokeConnection(connID)
	return replyText(cliMessages, lang).Text(clitext.HostConnectionMoved, clitext.Params{clitext.ParamID: connID, clitext.ParamOwner: state.OrgOwner(org)}), nil
}

func orgTargetOf(messages *hostMessages, raw string) (string, error) {
	org, isOrg := state.OrgOfOwner(strings.TrimSpace(raw))
	if !isOrg || org == "" {
		return "", wrapHost(messages, errOrgTargetWrong, "org.target_invalid", nil)
	}
	return org, nil
}

func actingPerson(ctx context.Context, messages *hostMessages, store *state.State) (string, error) {
	principal := principalOf(ctx)
	if person := personOf(store, principal); person != "" {
		return person, nil
	}
	if principal.ID == authz.LocalPrincipal {
		return state.LocalPersonID, nil
	}
	return "", wrapHost(messages, state.ErrOrgNotMember, "org.no_person", nil)
}

func firstOperand(input contracts.Input) string {
	if len(input.Rest) == 0 {
		return ""
	}
	return input.Rest[0]
}

func orgNameOf(messages *hostMessages, in contracts.Input) (string, error) {
	name := strings.TrimSpace(firstOperand(in))
	if name == "" {
		return "", wrapHost(messages, errOrgOperand, "org.name_missing", nil)
	}
	if strings.ContainsAny(name, " \t\n:") {
		return "", wrapHost(messages, errOrgOperand, "org.name_invalid", nil)
	}
	return name, nil
}

func orgRoleOf(messages *hostMessages, raw string) (state.OrgRole, error) {
	switch strings.TrimSpace(raw) {
	case "", orgRoleMemberFR, orgRoleMemberEN:
		return state.OrgRoleMember, nil
	case orgRoleAdminArg:
		return state.OrgRoleAdmin, nil
	}
	return "", wrapHost(messages, errOrgRoleWord, "org.role_invalid", nil)
}

func orgStoreError(messages *hostMessages, err error, org, person string) error {
	var roleErr *state.OrgRoleError
	switch {
	case errors.Is(err, state.ErrOrgExists):
		return wrapHost(messages, err, "org.exists", map[string]any{nameParam: org})
	case errors.Is(err, state.ErrOrgUnknown):
		return wrapHost(messages, err, "org.unknown", map[string]any{nameParam: org})
	case errors.Is(err, state.ErrOrgNotMember):
		return wrapHost(messages, err, "org.not_member", map[string]any{nameParam: org, "Person": person})
	case errors.As(err, &roleErr):
		return wrapHost(messages, err, "org.role", map[string]any{nameParam: org, "Role": string(roleErr.Required)})
	case errors.Is(err, state.ErrOrgLastAdmin):
		return wrapHost(messages, err, "org.last_admin", map[string]any{nameParam: org})
	case errors.Is(err, state.ErrOrgOwnsConnections):
		return wrapHost(messages, err, "org.owns_connections", map[string]any{nameParam: org})
	case errors.Is(err, state.ErrInviteExpired):
		return wrapHost(messages, err, "org.invite_expired", nil)
	case errors.Is(err, state.ErrInviteUnknown):
		return wrapHost(messages, err, "org.invite_unknown", nil)
	}
	return err
}

func newInviteToken() (string, error) {
	raw := make([]byte, orgTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}
