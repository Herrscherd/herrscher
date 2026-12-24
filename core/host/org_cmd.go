package host

import (
	"context"
	"errors"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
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
	orgRoleAdminArg = "admin"
	orgRoleMemberFR = "membre"
	orgRoleMemberEN = "member"
)

var (
	errOrgOperand          = localized.NewSentinel(clitext.HostFaultOrgOperand, "herrscher: an organisation operand is missing or malformed")
	errOrgRoleWord         = localized.NewSentinel(clitext.HostFaultOrgRoleWord, "herrscher: the organisation role is not a known role")
	errOrgTargetWrong      = localized.NewSentinel(clitext.HostFaultOrgTargetWrong, "herrscher: the move target is an organisation written org:<name>")
	errOrgMemberOperand    = localized.NewSentinel(clitext.HostFaultOrgMemberOperand, "herrscher: name the member to remove, by identifier, after the organisation")
	errConnectionMoveRight = localized.NewSentinel(clitext.HostFaultConnectionMove, "herrscher: moving a connection needs its owner, or an admin of the organisation that owns it: a share never moves one")
)

func createOrg(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, in contracts.Input) (string, error) {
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
	return cliMessages.For(lang).Text(clitext.HostOrgCreated, clitext.Params{clitext.ParamName: name}), nil
}

func inviteToOrg(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, input contracts.Input) (string, error) {
	name, err := orgNameOf(messages, input)
	if err != nil {
		return "", err
	}
	role, err := orgRoleOf(cliMessages, input.Get(orgRoleParam))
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
	token, err := state.NewInviteToken()
	if err != nil {
		return "", err
	}
	now := time.Now()
	expires := now.Add(orgInviteTTL)
	if err := store.IssueInvite(name, role, person, state.InviteDigest(token), expires, now); err != nil {
		return "", orgStoreError(messages, err, name, person)
	}
	reply := cliMessages.For(lang)
	return reply.Text(clitext.HostOrgInvited, clitext.Params{
		clitext.ParamName:    name,
		clitext.ParamRole:    string(role),
		clitext.ParamExpires: expires.Format(connTimeLayout),
		clitext.ParamToken:   token,
	}) + "\n" + reply.Text(clitext.ProjectInviteWarning, nil), nil
}

func joinOrg(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, in contracts.Input) (string, error) {
	token := strings.TrimSpace(firstOperand(in))
	if token == "" {
		return "", messages.CausedFailure(i18n.English, errOrgOperand, clitext.OrgTokenMissing, nil)
	}
	person, err := actingPerson(ctx, messages, store)
	if err != nil {
		return "", err
	}
	org, role, err := store.AcceptInvite(state.InviteDigest(token), person, time.Now())
	if err != nil {
		return "", orgStoreError(messages, err, "", person)
	}
	return cliMessages.For(lang).Text(clitext.HostOrgJoined, clitext.Params{clitext.ParamName: org.Name, clitext.ParamRole: string(role)}), nil
}

func listOrgMembers(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, input contracts.Input) (contracts.Result, error) {
	name, err := orgNameOf(messages, input)
	if err != nil {
		return contracts.Result{}, err
	}
	person, err := actingPerson(ctx, messages, store)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := store.RequireOrgRole(name, person, state.OrgRoleMember); err != nil {
		return contracts.Result{}, orgStoreError(messages, err, name, person)
	}
	org, _ := store.FindOrg(name)
	return cli.Rendered(org.Members, func(*clitext.Messages, i18n.Language) (string, error) {
		rows := make([]string, 0, len(org.Members))
		for _, member := range org.Members {
			rows = append(rows, cliMessages.For(lang).Text(clitext.HostOrgMemberRow, clitext.Params{clitext.ParamPerson: member.Person, clitext.ParamRole: string(member.Role)}))
		}
		return strings.Join(rows, "\n"), nil
	}), nil
}

func leaveOrg(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, relay *relayHub, input contracts.Input) (string, error) {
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
	return cliMessages.For(lang).Text(clitext.HostOrgLeft, clitext.Params{clitext.ParamName: name}), nil
}

func removeOrgMember(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, relay *relayHub, input contracts.Input) (string, error) {
	name, err := orgNameOf(messages, input)
	if err != nil {
		return "", err
	}
	member, err := orgMemberOperand(input)
	if err != nil {
		return "", messages.CausedFailure(i18n.English, err, clitext.OrgMemberMissing, nil)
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
	return cliMessages.For(lang).Text(clitext.HostOrgMemberRemoved, clitext.Params{clitext.ParamName: name, clitext.ParamPerson: member}), nil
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
	owner, err := isOwner(authz.PrincipalFrom(ctx), store)
	if err != nil {
		return err
	}
	if owner {
		return nil
	}
	person := personOf(store, authz.PrincipalFrom(ctx))
	if person == "" || !store.RightOn(connID, person).Manages {
		return errConnectionMoveRight
	}
	return nil
}

func moveConnection(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, relay *relayHub, input contracts.Input) (string, error) {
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
			return "", messages.CausedFailure(i18n.English, err, clitext.OrgConnectionInOrg, map[string]any{"ID": connID, clitext.ParamName: org})
		}
		return "", connectionStoreError(messages, err, connID)
	}
	relay.revokeConnection(connID)
	return cliMessages.For(lang).Text(clitext.HostConnectionMoved, clitext.Params{clitext.ParamID: connID, clitext.ParamOwner: state.OrgOwner(org)}), nil
}

func orgTargetOf(messages *clitext.Messages, raw string) (string, error) {
	org, isOrg := state.OrgOfOwner(strings.TrimSpace(raw))
	if !isOrg || org == "" {
		return "", messages.CausedFailure(i18n.English, errOrgTargetWrong, clitext.OrgTargetInvalid, nil)
	}
	return org, nil
}

func actingPerson(ctx context.Context, messages *clitext.Messages, store *state.State) (string, error) {
	person, err := requiredPersonOf(store, authz.PrincipalFrom(ctx))
	if err != nil {
		return "", messages.CausedFailure(i18n.English, state.ErrOrgNotMember, clitext.OrgNoPerson, nil)
	}
	return person, nil
}

func firstOperand(input contracts.Input) string {
	if len(input.Rest) == 0 {
		return ""
	}
	return input.Rest[0]
}

func orgNameOf(messages *clitext.Messages, in contracts.Input) (string, error) {
	name := strings.TrimSpace(firstOperand(in))
	if name == "" {
		return "", messages.CausedFailure(i18n.English, errOrgOperand, clitext.OrgNameMissing, nil)
	}
	if strings.ContainsAny(name, " \t\n:") {
		return "", messages.CausedFailure(i18n.English, errOrgOperand, clitext.OrgNameInvalid, nil)
	}
	return name, nil
}

type orgRoleWord struct {
	word string
	role state.OrgRole
}

func orgRoleWords() []orgRoleWord {
	return []orgRoleWord{
		{word: orgRoleAdminArg, role: state.OrgRoleAdmin},
		{word: orgRoleMemberFR, role: state.OrgRoleMember},
		{word: orgRoleMemberEN, role: state.OrgRoleMember},
	}
}

func orgRoleNames() []string {
	words := orgRoleWords()
	names := make([]string, 0, len(words))
	for _, entry := range words {
		names = append(names, entry.word)
	}
	return names
}

func orgRoleOf(cliMessages *clitext.Messages, raw string) (state.OrgRole, error) {
	word := strings.TrimSpace(raw)
	if word == "" {
		return state.OrgRoleMember, nil
	}
	for _, entry := range orgRoleWords() {
		if entry.word == word {
			return entry.role, nil
		}
	}
	return "", cliMessages.Failure(i18n.English, errOrgRoleWord, clitext.HostFaultOrgRoleInvalid, clitext.Params{clitext.ParamChoices: clitext.Choices(orgRoleNames())})
}

func orgStoreError(messages *clitext.Messages, err error, org, person string) error {
	var roleErr *state.OrgRoleError
	switch {
	case errors.Is(err, state.ErrOrgExists):
		return messages.CausedFailure(i18n.English, err, clitext.OrgExists, map[string]any{clitext.ParamName: org})
	case errors.Is(err, state.ErrOrgUnknown):
		return messages.CausedFailure(i18n.English, err, clitext.OrgUnknown, map[string]any{clitext.ParamName: org})
	case errors.Is(err, state.ErrOrgNotMember):
		return messages.CausedFailure(i18n.English, err, clitext.OrgNotMember, map[string]any{clitext.ParamName: org, "Person": person})
	case errors.As(err, &roleErr):
		return messages.CausedFailure(i18n.English, err, clitext.OrgRole, map[string]any{clitext.ParamName: org, "Role": string(roleErr.Required)})
	case errors.Is(err, state.ErrOrgLastAdmin):
		return messages.CausedFailure(i18n.English, err, clitext.OrgLastAdmin, map[string]any{clitext.ParamName: org})
	case errors.Is(err, state.ErrOrgOwnsConnections):
		return messages.CausedFailure(i18n.English, err, clitext.OrgOwnsConnections, map[string]any{clitext.ParamName: org})
	case errors.Is(err, state.ErrInviteExpired):
		return messages.CausedFailure(i18n.English, err, clitext.OrgInviteExpired, nil)
	case errors.Is(err, state.ErrInviteUnknown):
		return messages.CausedFailure(i18n.English, err, clitext.OrgInviteUnknown, nil)
	}
	return err
}
