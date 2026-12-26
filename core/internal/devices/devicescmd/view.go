package devicescmd

import (
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devices"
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

type pendingView struct {
	Name        string    `json:"name,omitempty"`
	Role        string    `json:"role"`
	Fingerprint string    `json:"fingerprint"`
	RedeemedAt  time.Time `json:"redeemedAt"`
}

type deviceListing struct {
	Devices     []deviceView `json:"devices"`
	Pending     *pendingView `json:"pending,omitempty"`
	LinkSeconds int64        `json:"linkSeconds"`
}

func (l deviceListing) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	return renderDeviceListing(messages, lang, l), nil
}

func listingOf(registry *devices.Registry, assignments map[string]authz.Holder, now time.Time) deviceListing {
	listing := deviceListing{Devices: make([]deviceView, 0, len(registry.Devices)), LinkSeconds: int64(devices.PairingWindowLength / time.Second)}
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
			Route:       devices.RouteOf(device.Tailnet),
			Certificate: device.CertStateAt(now).String(),
			CertExpiry:  device.CertExpiry(),
			LifetimeEnd: device.LifetimeEndsAt(),
			lifecycle:   device.StatusAt(now),
			certState:   device.CertStateAt(now),
			nearingEnd:  device.LifetimeNearing(now),
		}
		if device.Tailnet != nil {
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
	if device.Route == devices.RouteTailnet {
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

func renderDeviceListing(messages *clitext.Messages, lang i18n.Language, listing deviceListing) string {
	text := messages.For(lang)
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
