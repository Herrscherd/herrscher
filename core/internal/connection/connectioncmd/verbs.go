package connectioncmd

import (
	"context"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
)

const shareWords = 2

func (c commands) list(ctx context.Context, input command.Input) (contracts.Result, error) {
	if input.Bool(paramShared) {
		shares, err := c.Sharing.Shares(ctx, cli.FirstOperand("", input.Rest))
		if err != nil {
			return contracts.Result{}, err
		}
		return contracts.DataResult(shareListing(shares)), nil
	}
	listed, err := c.Registry.List()
	if err != nil {
		return contracts.Result{}, err
	}
	if input.JSON {
		listed = c.Registry.WithKeyHints(ctx, listed)
	}
	return contracts.DataResult(listingOf(listed)), nil
}

func (c commands) log(ctx context.Context, input command.Input) (contracts.Result, error) {
	limit, err := c.limitOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	connID, group := operand(input), input.Bool(paramGroup)
	switch {
	case connID == "" && !group:
		return contracts.Result{}, errRefMissing
	case connID == "":
		groups, readErr := c.Log.All(ctx, limit)
		if readErr != nil {
			return contracts.Result{}, readErr
		}
		return contracts.DataResult(groupsOf(groups)), nil
	}
	calls, err := c.Log.Of(ctx, connID, limit)
	if err != nil {
		return contracts.Result{}, err
	}
	if group {
		return contracts.DataResult(groupsOf([]connection.Calls{calls})), nil
	}
	return contracts.DataResult(callListing(groupOf(calls))), nil
}

func (c commands) limitOf(input command.Input) (int, error) {
	value := strings.TrimSpace(input.Get(paramLimit))
	if value == "" {
		return connection.LogDefault, nil
	}
	limit, err := strconv.Atoi(value)
	if err != nil || limit <= 0 {
		return 0, c.Messages.CausedFailure(i18n.English, errLimit, clitext.ConnectionLimitInvalid, clitext.Printable(clitext.Params{clitext.ParamName: value}))
	}
	if limit > connection.LogMaximum {
		return 0, c.Messages.CausedFailure(i18n.English, errLimitMaximum, clitext.ConnectionLimitTooLarge, clitext.Printable(clitext.Params{clitext.ParamName: value, clitext.ParamMax: connection.LogMaximum}))
	}
	return limit, nil
}

func (c commands) add(ctx context.Context, input command.Input) (contracts.Result, error) {
	subscription, withToken := input.Bool(paramSubscription), input.Bool(paramToken)
	if subscription && withToken {
		return contracts.Result{}, cli.Phrase(c.Messages.Line(c.Language(), clitext.HostFaultConnectionAuthConflict, nil), errAuthConflict)
	}
	ref, err := requiredOperand(input)
	if err != nil {
		return contracts.Result{}, err
	}
	declaration := connection.Declaration{
		Ref:          ref,
		Owner:        strings.TrimSpace(input.Get(paramOwner)),
		Default:      input.Bool(paramDefault),
		Subscription: subscription,
	}
	if withToken {
		declaration.Token = c.askToken
	}
	connID, err := c.Registry.Declare(ctx, declaration)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(c.text(clitext.HostConnectionAdded, clitext.Params{clitext.ParamID: connID})), nil
}

func (c commands) askToken() (string, error) {
	secret, err := c.Secret()
	if err != nil {
		return "", err
	}
	token := strings.TrimSpace(secret)
	if token == "" {
		return "", errTokenEmpty
	}
	return token, nil
}

func (c commands) remove(ctx context.Context, input command.Input) (contracts.Result, error) {
	connID, err := requiredOperand(input)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.Result{}, c.Registry.Remove(ctx, connID)
}

func (c commands) revoke(ctx context.Context, input command.Input) (contracts.Result, error) {
	connID, session := operand(input), strings.TrimSpace(input.Get(paramSession))
	if connID == "" && session == "" {
		return contracts.Result{}, errRefMissing
	}
	ended, err := c.Sharing.Revoke(ctx, connID, session)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(c.text(clitext.HostConnectionRevoked, clitext.Params{clitext.ParamCount: ended})), nil
}

func (c commands) makeDefault(ctx context.Context, input command.Input) (contracts.Result, error) {
	connID, err := requiredOperand(input)
	if err != nil {
		return contracts.Result{}, err
	}
	err = c.Registry.MakeDefault(ctx, connID)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(c.text(clitext.HostConnectionDefault, clitext.Params{clitext.ParamID: connID})), nil
}

func (c commands) share(ctx context.Context, input command.Input) (contracts.Result, error) {
	connID, person, err := shareOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	level, err := c.levelOf(input, clitext.HostFaultConnectionShareLevel)
	if err != nil {
		return contracts.Result{}, err
	}
	shareID, err := c.Sharing.Share(ctx, connID, person, level)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(c.text(clitext.HostConnectionShareAdded, clitext.Params{clitext.ParamID: shareID, clitext.ParamLevel: level.String()})), nil
}

func (c commands) unshare(ctx context.Context, input command.Input) (contracts.Result, error) {
	connID, person, err := shareOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	shareID, ended, err := c.Sharing.Unshare(ctx, connID, person)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(c.text(clitext.HostConnectionShareRemoved, clitext.Params{clitext.ParamID: shareID, clitext.ParamCount: ended})), nil
}

func (c commands) move(ctx context.Context, input command.Input) (contracts.Result, error) {
	connID, err := positional(input)
	if err != nil {
		return contracts.Result{}, err
	}
	owner, err := c.Transfers.Transfer(ctx, connID, input.Get(paramTo))
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(c.text(clitext.HostConnectionMoved, clitext.Params{clitext.ParamID: connID, clitext.ParamOwner: owner})), nil
}

func (c commands) request(ctx context.Context, input command.Input) (contracts.Result, error) {
	connID, err := positional(input)
	if err != nil {
		return contracts.Result{}, err
	}
	level, err := c.levelOf(input, clitext.HostFaultConnectionRequestLevel)
	if err != nil {
		return contracts.Result{}, err
	}
	request, err := c.Access.Request(ctx, connID, level)
	if err != nil {
		return contracts.Result{}, err
	}
	reply := clitext.Key(clitext.HostConnectionAccessAsked)
	if request.Held {
		reply = clitext.HostConnectionAccessHeld
	}
	return contracts.DataResult(c.text(reply, clitext.Params{clitext.ParamPerson: request.Person, clitext.ParamConnection: connID})), nil
}

func (c commands) levelOf(input command.Input, refusal clitext.Key) (contracts.Level, error) {
	raw := strings.TrimSpace(input.Get(paramAccess))
	if raw == "" {
		return contracts.LevelRead, nil
	}
	level, err := contracts.ParseLevel(raw)
	if err != nil {
		return 0, c.Messages.Failure(i18n.English, errLevel, refusal, clitext.Params{clitext.ParamChoices: clitext.Choices(connection.LevelNames())})
	}
	return level, nil
}

func shareOf(input command.Input) (string, string, error) {
	connID, err := positional(input)
	if err != nil {
		return "", "", err
	}
	if len(input.Rest) != shareWords {
		return "", "", errShareTarget
	}
	person := strings.TrimSpace(input.Rest[1])
	if person == "" {
		return "", "", errShareTarget
	}
	return connID, person, nil
}

func positional(input command.Input) (string, error) {
	connID := cli.FirstOperand("", input.Rest)
	if connID == "" {
		return "", errRefMissing
	}
	return connID, nil
}

func requiredOperand(input command.Input) (string, error) {
	connID := operand(input)
	if connID == "" {
		return "", errRefMissing
	}
	return connID, nil
}

func operand(input command.Input) string {
	return cli.FirstOperand(input.Get(paramRef), input.Rest)
}
