// Package devicescmd is the commands about paired devices and the routes they take.
package devicescmd

import (
	"context"
	"errors"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devicelink"
	"github.com/Herrscherd/herrscher/core/internal/devices"
)

// FamilyName is the family of the device commands.
const FamilyName = "device"

const (
	verbDeny       = "deny"
	deviceResource = contracts.Resource(FamilyName)
)

// Announcer keeps the announcement on the local network in step with the pairing window.
type Announcer interface {
	Reconcile(now time.Time) error
}

// Needs is what the device commands work with. Announcer is nil when no daemon runs in this process.
type Needs struct {
	Messages    *clitext.Messages
	Lang        func() i18n.Language
	Desk        *devices.Desk
	Assignments func() (map[string]authz.Holder, error)
	Listening   func() (bool, error)
	Announcer   Announcer
}

type commands struct {
	Needs
}

// Family returns the commands that pair devices with the daemon.
func Family(needs Needs) (command.FamilyNode, error) {
	return commands{Needs: needs}.node()
}

func (c commands) node() (command.FamilyNode, error) {
	var failures []error
	name := func(text string) command.Name { return cli.TreeName(text, &failures) }
	node := command.Family(
		name(FamilyName), contracts.RoleOperator,
		command.Leaf(name("pair"), contracts.EffectAdmin, c.pairRun).HumanDecides(cli.AlwaysHuman).Access(deviceResource).
			ValueParam("name", clitext.CmdParamDevicePairName, false).
			ValueParam("role", clitext.CmdParamDevicePairRole, false).
			ValueParam("platform", clitext.CmdParamDevicePairPlatform, false),
		command.Leaf(name("approve"), contracts.EffectAdmin, c.approveRun).HumanDecides(cli.AlwaysHuman).Role(contracts.RoleOwner).Access(deviceResource).
			ValueParam("code", clitext.CmdParamDeviceApproveCode, false).
			ValueParam("fingerprint", clitext.CmdParamDeviceApproveFingerprint, false),
		command.Leaf(name(verbDeny), contracts.EffectAdmin, c.denyRun).HumanDecides(cli.AlwaysHuman).Access(deviceResource).
			ValueParam("code", clitext.CmdParamDeviceDenyCode, false),
		command.Leaf(name("list"), contracts.EffectRead, c.listRun),
		command.Leaf(name("revoke"), contracts.EffectAdmin, c.revokeRun).HumanDecides(cli.AlwaysHuman).Access(deviceResource).
			ValueParam("id", clitext.CmdParamDeviceRevokeID, false),
	).Sessions(command.SessionNever).Stewards(command.SessionNever).RoleRefusal(string(ErrNeedsRoles.Key()))
	if len(failures) > 0 {
		return command.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (c commands) pairRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	return cli.Data(c.pair(ctx, c.Lang(), input))
}

func (c commands) approveRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	return cli.Data(c.approve(ctx, c.Lang(), input))
}

func (c commands) denyRun(_ context.Context, input command.Input) (contracts.Result, error) {
	return cli.Data(c.deny(c.Lang(), input))
}

func (c commands) listRun(_ context.Context, _ command.Input) (contracts.Result, error) {
	listing, err := c.list()
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(listing), nil
}

func (c commands) revokeRun(_ context.Context, input command.Input) (contracts.Result, error) {
	return cli.Data(c.revoke(c.Lang(), input))
}

func (c commands) pair(ctx context.Context, lang i18n.Language, input command.Input) (string, error) {
	name := strings.TrimSpace(input.Get("name"))
	grantedRole := authz.RoleViewer
	if role := strings.TrimSpace(input.Get("role")); role != "" {
		parsed, err := authz.ParseRole(role)
		if err != nil {
			return "", c.Messages.CausedFailure(lang, err, clitext.HostDeviceRoleUngrantable, nil)
		}
		grantedRole = parsed
	}
	platform, err := devices.ParsePlatform(strings.TrimSpace(input.Get("platform")))
	if err != nil {
		return "", errPlatformUnknown
	}
	listening, err := c.Listening()
	if err != nil {
		return "", err
	}
	opening, err := c.Desk.Open(ctx, name, grantedRole, platform)
	if err != nil {
		return "", err
	}
	text := c.Messages.For(lang)
	out := text.Text(clitext.HostDevicePaired, clitext.Params{
		clitext.ParamCode:        opening.Code.String(),
		clitext.ParamRole:        grantedRole.String(),
		clitext.ParamFingerprint: opening.Pin.String(),
	})
	switch {
	case !listening:
		out += "\n" + text.Text(clitext.HostDeviceNoListener, nil)
	case c.Announcer != nil:
		out += "\n" + c.announcement(text, opening.At)
	}
	return out, nil
}

func (c commands) announcement(text *clitext.Translator, now time.Time) string {
	switch err := c.Announcer.Reconcile(now); {
	case err == nil:
		return text.Text(clitext.HostDeviceAnnounced, nil)
	case errors.Is(err, devicelink.ErrAnnounceDisabled):
		return text.Text(clitext.HostDeviceAnnounceOff, nil)
	case errors.Is(err, devicelink.ErrAnnounceNoDirect):
		return text.Text(clitext.HostDeviceAnnounceNoDirect, nil)
	}
	return text.Text(clitext.HostDeviceAnnounceFailed, nil)
}

func (c commands) approve(ctx context.Context, lang i18n.Language, input command.Input) (string, error) {
	code, err := codeOperand(input)
	if err != nil {
		return "", err
	}
	typed := strings.TrimSpace(input.Get("fingerprint"))
	if typed == "" {
		return c.preview(lang, code)
	}
	fingerprint, err := devices.ParseFingerprint(typed)
	if err != nil {
		return "", err
	}
	return c.sign(ctx, lang, code, fingerprint)
}

func (c commands) preview(lang i18n.Language, code devices.PairingCode) (string, error) {
	preview, err := c.Desk.Preview(code)
	if err != nil {
		return "", err
	}
	text := c.Messages.For(lang)
	name := preview.Name
	if name == "" {
		name = text.Text(clitext.HostDeviceUnnamed, nil)
	}
	return text.Text(clitext.HostDevicePreview, clitext.Params{
		clitext.ParamName:        name,
		clitext.ParamRole:        preview.Role.String(),
		clitext.ParamFingerprint: preview.Fingerprint,
	}), nil
}

func (c commands) sign(ctx context.Context, lang i18n.Language, code devices.PairingCode, fingerprint devices.Fingerprint) (string, error) {
	enrolment, first, err := c.Desk.Approve(ctx, code, fingerprint)
	if err != nil {
		return "", err
	}
	role := enrolment.Role.String()
	name := enrolment.Device.Name
	if name == "" {
		name = enrolment.Device.ID.String()
	}
	text := c.Messages.For(lang)
	out := text.Text(clitext.HostDeviceApproved, clitext.Params{
		clitext.ParamID:          enrolment.Device.ID.String(),
		clitext.ParamName:        name,
		clitext.ParamRole:        role,
		clitext.ParamFingerprint: enrolment.Fingerprint,
	})
	if first {
		out += "\n" + text.Text(clitext.HostDeviceFirstGrant, nil)
	}
	return out, nil
}

func (c commands) deny(lang i18n.Language, input command.Input) (string, error) {
	code, err := codeOperand(input)
	if err != nil {
		return "", err
	}
	if err := c.Desk.Deny(code); err != nil {
		return "", err
	}
	return c.Messages.For(lang).Text(clitext.HostDeviceDenied, nil), nil
}

func (c commands) list() (deviceListing, error) {
	assignments, err := c.Assignments()
	if err != nil {
		return deviceListing{}, err
	}
	var listing deviceListing
	c.Desk.View(func(registry *devices.Registry, now time.Time) {
		listing = listingOf(registry, assignments, now)
	})
	return listing, nil
}

func (c commands) revoke(lang i18n.Language, input command.Input) (string, error) {
	operand := strings.TrimSpace(cli.FirstOperand(input.Get("id"), input.Rest))
	if operand == "" {
		return "", errIDMissing
	}
	deviceID, err := devices.ParseDeviceID(operand)
	if err != nil {
		return "", err
	}
	if err := c.Desk.Revoke(deviceID); err != nil {
		return "", err
	}
	return c.Messages.For(lang).Text(clitext.HostDeviceRevoked, clitext.Params{clitext.ParamID: deviceID.String()}), nil
}

func codeOperand(input command.Input) (devices.PairingCode, error) {
	operand := strings.TrimSpace(cli.FirstOperand(input.Get("code"), input.Rest))
	if operand == "" {
		return devices.PairingCode{}, errCodeMissing
	}
	return devices.ParsePairingCode(operand)
}
