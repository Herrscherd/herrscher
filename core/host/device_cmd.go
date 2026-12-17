package host

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errDeviceIDMissing       = localized.NewSentinel(clitext.HostDeviceIDMissing, "name a device (see `device list`)")
	errDeviceCodeMissing     = localized.NewSentinel(clitext.HostDeviceCodeMissing, "name the pairing code that `device pair` printed")
	errDevicePlatformUnknown = localized.NewSentinel(clitext.HostFaultDevicePlatformUnknown, "the platform of a device is computer or phone")
	errDeviceNeedsRoles      = localized.NewSentinel(clitext.DeviceFaultNeedsRoles, "the device verbs need a role table: grant a role with `role grant` first, until then only the local operator runs them")
)

type deviceView struct {
	ID          string    `json:"id"`
	Name        string    `json:"name,omitempty"`
	Platform    string    `json:"platform"`
	Role        string    `json:"role"`
	Status      string    `json:"status"`
	Fingerprint string    `json:"fingerprint"`
	CreatedAt   time.Time `json:"createdAt"`
	LastSeen    time.Time `json:"lastSeen"`
	Route       string    `json:"route"`
	Node        string    `json:"node,omitempty"`
	Login       string    `json:"login,omitempty"`
	Certificate string    `json:"certificate"`
	CertExpiry  time.Time `json:"certExpiresAt"`
	LifetimeEnd time.Time `json:"lifetimeEndsAt"`
	lifecycle   devices.Status
	certState   devices.CertState
	nearingEnd  bool
}

const (
	pairingRouteLocal   = "local"
	pairingRouteTailnet = "tailnet"
)

type pendingView struct {
	Name        string    `json:"name,omitempty"`
	Role        string    `json:"role"`
	Fingerprint string    `json:"fingerprint"`
	RedeemedAt  time.Time `json:"redeemedAt"`
}

type deviceListing struct {
	Devices []deviceView `json:"devices"`
	Pending *pendingView `json:"pending,omitempty"`
}

type deviceVerbs struct {
	cliMessages *clitext.Messages
	lang        languageSource
	store       *state.State
	gate        *devices.AuthorityGate
	clock       func() time.Time
	listening   func() (bool, error)
	announce    pairingAnnouncer
}

func addAccessCommands(reg *cli.Registry, cliMessages *clitext.Messages, lang languageSource, store *state.State, clock func() time.Time, listening func() (bool, error), announce pairingAnnouncer, classes *verbClassSlot) error {
	if err := addRoleCommands(reg, cliMessages, lang, store, classes); err != nil {
		return err
	}
	return addDeviceCommands(reg, cliMessages, lang, store, clock, listening, announce)
}

func addDeviceCommands(reg *cli.Registry, cliMessages *clitext.Messages, lang languageSource, store *state.State, clock func() time.Time, listening func() (bool, error), announce pairingAnnouncer) error {
	deviceDeps := deviceVerbs{cliMessages: cliMessages, lang: lang, store: store, gate: &devices.AuthorityGate{}, clock: clock, listening: listening, announce: announce}
	var verbs cli.Declared
	verbs.Add(devicePairVerb(deviceDeps))
	verbs.Add(deviceApproveVerb(deviceDeps))
	verbs.Add(deviceDenyVerb(deviceDeps))
	verbs.Add(deviceListVerb(deviceDeps))
	verbs.Add(deviceRevokeVerb(deviceDeps))
	return verbs.AddTo(reg)
}

func devicePairVerb(verbs deviceVerbs) (contracts.Cmd, error) {
	return contracts.New("device", "pair").Access("device", contracts.LevelAdmin).
		Help(clitext.CmdHelpDevicePair).
		ValueParam("name", clitext.CmdParamDevicePairName, false).
		ValueParam("role", clitext.CmdParamDevicePairRole, false).
		ValueParam("platform", clitext.CmdParamDevicePairPlatform, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(verbs.pair(ctx, verbs.lang(), input))
		})
}

func (v deviceVerbs) pair(ctx context.Context, lang i18n.Language, input contracts.Input) (string, error) {
	name := strings.TrimSpace(input.Get("name"))
	role := strings.TrimSpace(input.Get("role"))
	if role == "" {
		role = authz.RoleViewer.String()
	}
	grantedRole, err := authz.ParseRole(role)
	if err != nil {
		return "", fmt.Errorf("%w: %w", devices.ErrUngrantableRole, err)
	}
	platform, err := devices.ParsePlatform(strings.TrimSpace(input.Get("platform")))
	if err != nil {
		return "", errDevicePlatformUnknown
	}
	listening, err := v.listening()
	if err != nil {
		return "", err
	}
	now := v.clock()
	authority, err := v.gate.LoadOrCreate(ctx, v.store.PrivateDir(), now, rand.Reader, enrolledDevices(v.store))
	if err != nil {
		return "", err
	}
	var code devices.PairingCode
	err = v.store.UpdateDevices(now, func(registry *devices.Registry) error {
		opened, openErr := registry.OpenWindowOn(now, name, grantedRole, platform, rand.Reader)
		code = opened
		return openErr
	})
	if err != nil {
		return "", err
	}
	slog.Info("device pairing window opened", "name", name, "role", role, "platform", string(platform))
	pin := devices.PinOf(authority.AuthorityCertificate())
	text := replyText(v.cliMessages, lang)
	out := text.Text(clitext.HostDevicePaired, clitext.Params{
		clitext.ParamCode:        code.String(),
		clitext.ParamRole:        role,
		clitext.ParamFingerprint: pin.String(),
	})
	switch {
	case !listening:
		out += "\n" + text.Text(clitext.HostDeviceNoListener, nil)
	case v.announce != nil:
		out += "\n" + v.announcement(text, now)
	}
	return out, nil
}

func (v deviceVerbs) announcement(text *clitext.Translator, now time.Time) string {
	switch err := v.announce.Reconcile(now); {
	case err == nil:
		return text.Text(clitext.HostDeviceAnnounced, nil)
	case errors.Is(err, errAnnounceDisabled):
		return text.Text(clitext.HostDeviceAnnounceOff, nil)
	case errors.Is(err, errAnnounceNoDirect):
		return text.Text(clitext.HostDeviceAnnounceNoDirect, nil)
	}
	return text.Text(clitext.HostDeviceAnnounceFailed, nil)
}

func deviceApproveVerb(verbs deviceVerbs) (contracts.Cmd, error) {
	return contracts.New("device", "approve").Access("device", contracts.LevelAdmin).
		Help(clitext.CmdHelpDeviceApprove).
		ValueParam("code", clitext.CmdParamDeviceApproveCode, false).
		ValueParam("fingerprint", clitext.CmdParamDeviceApproveFingerprint, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(verbs.approve(ctx, verbs.lang(), input))
		})
}

func (v deviceVerbs) approve(ctx context.Context, lang i18n.Language, input contracts.Input) (string, error) {
	code, err := codeOperand(input)
	if err != nil {
		return "", err
	}
	typed := strings.TrimSpace(input.Get("fingerprint"))
	if typed == "" {
		return v.preview(lang, code)
	}
	fingerprint, err := devices.ParseFingerprint(typed)
	if err != nil {
		return "", err
	}
	return v.sign(ctx, lang, code, fingerprint)
}

func (v deviceVerbs) preview(lang i18n.Language, code devices.PairingCode) (string, error) {
	var preview devices.Preview
	now := v.clock()
	err := v.store.UpdateDevices(now, func(registry *devices.Registry) error {
		shown, previewErr := registry.Preview(now, code)
		preview = shown
		return previewErr
	})
	if err != nil {
		return "", err
	}
	text := replyText(v.cliMessages, lang)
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

func (v deviceVerbs) sign(ctx context.Context, lang i18n.Language, code devices.PairingCode, fingerprint devices.Fingerprint) (string, error) {
	now := v.clock()
	enrolment, first, err := v.store.EnrollDevice(now, func(registry *devices.Registry) (devices.Enrolment, error) {
		sign := func(csr *x509.CertificateRequest, deviceID devices.DeviceID, signedAt, validUntil time.Time) (*x509.Certificate, error) {
			authority, authorityErr := v.gate.LoadOrCreate(ctx, v.store.PrivateDir(), signedAt, rand.Reader, registry.Enrolled())
			if authorityErr != nil {
				return nil, authorityErr
			}
			return authority.SignClientUntil(csr, deviceID, signedAt, validUntil, rand.Reader)
		}
		return registry.Approve(now, code, fingerprint, rand.Reader, sign)
	})
	if err != nil {
		return "", err
	}
	role := enrolment.Role.String()
	name := enrolment.Device.Name
	if name == "" {
		name = enrolment.Device.ID.String()
	}
	slog.Info("device approved", "device", enrolment.Device.ID.String(), "role", role)
	text := replyText(v.cliMessages, lang)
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

func deviceDenyVerb(verbs deviceVerbs) (contracts.Cmd, error) {
	return contracts.New("device", verbDeny).Access("device", contracts.LevelAdmin).
		Help(clitext.CmdHelpDeviceDeny).
		ValueParam("code", clitext.CmdParamDeviceDenyCode, false).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(verbs.deny(verbs.lang(), input))
		})
}

func (v deviceVerbs) deny(lang i18n.Language, input contracts.Input) (string, error) {
	code, err := codeOperand(input)
	if err != nil {
		return "", err
	}
	now := v.clock()
	var closed devices.Window
	err = v.store.UpdateDevices(now, func(registry *devices.Registry) error {
		if registry.Pairing != nil {
			closed = *registry.Pairing
		}
		return registry.Deny(now, code)
	})
	if err != nil {
		return "", err
	}
	slog.Info("device pairing window closed without a grant", "name", closed.Name, "role", closed.Role.String(), "redeemed", closed.Pending != nil)
	return replyText(v.cliMessages, lang).Text(clitext.HostDeviceDenied, nil), nil
}

func deviceListVerb(verbs deviceVerbs) (contracts.Cmd, error) {
	return contracts.New("device", "list").Reads().
		Help(clitext.CmdHelpDeviceList).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(verbs.list(verbs.lang(), input.JSON))
		})
}

func (v deviceVerbs) list(lang i18n.Language, asJSON bool) (string, error) {
	now := v.clock()
	assignments, err := assignmentsOf(v.store)
	if err != nil {
		return "", err
	}
	var listing deviceListing
	v.store.ViewDevices(func(registry *devices.Registry) {
		listing = listingOf(registry, assignments, now)
	})
	if asJSON {
		body, err := json.Marshal(listing)
		return string(body), err
	}
	return renderDeviceListing(v.cliMessages, lang, listing), nil
}

func listingOf(registry *devices.Registry, assignments map[string]authz.Holder, now time.Time) deviceListing {
	listing := deviceListing{Devices: make([]deviceView, 0, len(registry.Devices))}
	for idx := range registry.Devices {
		device := &registry.Devices[idx]
		view := deviceView{
			ID:          device.ID.String(),
			Name:        device.Name,
			Platform:    string(device.Kind()),
			Role:        authz.HolderOf(device.ID.Principal(), assignments).String(),
			Status:      device.StatusAt(now).String(),
			Fingerprint: device.Fingerprint,
			CreatedAt:   device.CreatedAt,
			LastSeen:    device.LastSeen,
			Route:       pairingRouteLocal,
			Certificate: device.CertStateAt(now).String(),
			CertExpiry:  device.CertExpiry(),
			LifetimeEnd: device.LifetimeEndsAt(),
			lifecycle:   device.StatusAt(now),
			certState:   device.CertStateAt(now),
			nearingEnd:  device.LifetimeNearing(now),
		}
		if device.Tailnet != nil {
			view.Route = pairingRouteTailnet
			view.Node = device.Tailnet.StableID
			view.Login = device.Tailnet.Login
		}
		listing.Devices = append(listing.Devices, view)
	}
	if registry.Pairing != nil && registry.Pairing.Pending != nil {
		listing.Pending = &pendingView{
			Name:        registry.Pairing.Name,
			Role:        registry.Pairing.Role.String(),
			Fingerprint: registry.Pairing.Pending.Fingerprint,
			RedeemedAt:  registry.Pairing.Pending.RedeemedAt,
		}
	}
	return listing
}

func routeLine(text *clitext.Translator, device *deviceView) string {
	if device.Route == pairingRouteTailnet {
		login := device.Login
		if login == "" {
			login = "-"
		}
		return text.Text(clitext.HostDeviceRouteTailnet, clitext.Params{
			clitext.ParamNode:  device.Node,
			clitext.ParamLogin: login,
		})
	}
	return text.Text(clitext.HostDeviceRouteLocal, nil)
}

func certLine(text *clitext.Translator, device *deviceView) string {
	return text.Text(certStateKey(device.certState), clitext.Params{
		clitext.ParamWhen: device.CertExpiry.Format(time.RFC3339),
	})
}

func lifetimeLine(text *clitext.Translator, device *deviceView) string {
	return text.Text(lifetimeKey(device.nearingEnd), clitext.Params{clitext.ParamWhen: device.LifetimeEnd.Format(time.RFC3339)})
}

func lifetimeKey(nearingEnd bool) clitext.Key {
	if nearingEnd {
		return clitext.HostDeviceLifetimeNearing
	}
	return clitext.HostDeviceLifetime
}

func certStateKey(certState devices.CertState) clitext.Key {
	switch certState {
	case devices.CertRenewalDue:
		return clitext.HostDeviceCertDue
	case devices.CertExpired:
		return clitext.HostDeviceCertExpired
	case devices.CertValid:
		return clitext.HostDeviceCertValid
	}
	return clitext.HostDeviceCertValid
}

func renderDeviceListing(cliMessages *clitext.Messages, lang i18n.Language, listing deviceListing) string {
	text := replyText(cliMessages, lang)
	if len(listing.Devices) == 0 && listing.Pending == nil {
		return text.Text(clitext.HostDeviceNone, nil)
	}
	var body strings.Builder
	for idx := range listing.Devices {
		device := &listing.Devices[idx]
		name := device.Name
		if name == "" {
			name = device.ID
		}
		row := text.Text(clitext.HostDeviceRow, clitext.Params{
			clitext.ParamID:     device.ID,
			clitext.ParamName:   name,
			clitext.ParamRole:   device.Role,
			clitext.ParamStatus: text.Text(statusKey(device.lifecycle), nil),
			clitext.ParamWhen:   device.LastSeen.Format(time.RFC3339),
		})
		body.WriteString("- " + row + "\n")
		body.WriteString(routeLine(text, device) + "\n")
		body.WriteString(certLine(text, device) + "\n")
		body.WriteString(lifetimeLine(text, device) + "\n")
	}
	if listing.Pending != nil {
		body.WriteString(text.Text(clitext.HostDevicePending, clitext.Params{
			clitext.ParamName:        listing.Pending.Name,
			clitext.ParamRole:        listing.Pending.Role,
			clitext.ParamFingerprint: listing.Pending.Fingerprint,
		}) + "\n")
	}
	return body.String()
}

func deviceRevokeVerb(verbs deviceVerbs) (contracts.Cmd, error) {
	return contracts.New("device", "revoke").Access("device", contracts.LevelAdmin).
		Help(clitext.CmdHelpDeviceRevoke).
		ValueParam("id", clitext.CmdParamDeviceRevokeID, false).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(verbs.revoke(verbs.lang(), input))
		})
}

func (v deviceVerbs) revoke(lang i18n.Language, input contracts.Input) (string, error) {
	operand := strings.TrimSpace(firstOf(input.Get("id"), input.Rest))
	if operand == "" {
		return "", errDeviceIDMissing
	}
	deviceID, err := devices.ParseDeviceID(operand)
	if err != nil {
		return "", err
	}
	now := v.clock()
	err = v.store.UpdateDevices(now, func(registry *devices.Registry) error {
		return registry.Revoke(now, deviceID)
	})
	if err != nil {
		return "", err
	}
	slog.Info("device revoked", "device", deviceID.String(), "role", v.store.RoleNames()[deviceID.Principal().ID])
	return replyText(v.cliMessages, lang).Text(clitext.HostDeviceRevoked, clitext.Params{clitext.ParamID: deviceID.String()}), nil
}

func codeOperand(input contracts.Input) (devices.PairingCode, error) {
	operand := strings.TrimSpace(firstOf(input.Get("code"), input.Rest))
	if operand == "" {
		return devices.PairingCode{}, errDeviceCodeMissing
	}
	return devices.ParsePairingCode(operand)
}

func statusKey(status devices.Status) clitext.Key {
	switch status {
	case devices.StatusActive:
		return clitext.HostDeviceStatusActive
	case devices.StatusExpired:
		return clitext.HostDeviceStatusExpired
	case devices.StatusRevoked:
		return clitext.HostDeviceStatusRevoked
	}
	return clitext.HostDeviceStatusActive
}
