package devices

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// DeskStore keeps the paired devices, the roles granted to them and the directory of the daemon's private keys.
type DeskStore interface {
	ViewDevices(view func(*Registry))
	UpdateDevices(now time.Time, update func(*Registry) error) error
	EnrollDevice(now time.Time, approve func(*Registry) (Enrolment, error)) (Enrolment, bool, error)
	RoleNames() map[string]string
	PrivateDir() string
}

// Desk is where the operator pairs devices with the daemon and revokes them.
type Desk struct {
	store DeskStore
	clock func() time.Time
	gate  AuthorityGate
}

// NewDesk returns the desk that works on store.
func NewDesk(store DeskStore, clock func() time.Time) *Desk {
	return &Desk{store: store, clock: clock}
}

// Opening is a pairing window that has just been opened: its code and the pin of the authority the device will meet.
type Opening struct {
	Code PairingCode
	Pin  AuthorityPin
	At   time.Time
}

// Open opens the pairing window for a device that will hold role once approved.
func (d *Desk) Open(ctx context.Context, name string, role authz.Role, platform Platform) (Opening, error) {
	now := d.clock()
	authority, err := d.gate.LoadOrCreate(ctx, d.store.PrivateDir(), now, rand.Reader, EnrolledIn(d.store.ViewDevices))
	if err != nil {
		return Opening{}, err
	}
	var code PairingCode
	err = d.store.UpdateDevices(now, func(registry *Registry) error {
		opened, openErr := registry.OpenWindowOn(now, name, role, platform, rand.Reader)
		code = opened
		return openErr
	})
	if err != nil {
		return Opening{}, err
	}
	slog.Info("device pairing window opened", "name", name, "role", role.String(), "platform", string(platform))
	return Opening{Code: code, Pin: PinOf(authority.AuthorityCertificate()), At: now}, nil
}

// Preview returns the device that waits for approval under code.
func (d *Desk) Preview(code PairingCode) (Preview, error) {
	var preview Preview
	now := d.clock()
	err := d.store.UpdateDevices(now, func(registry *Registry) error {
		shown, previewErr := registry.Preview(now, code)
		preview = shown
		return previewErr
	})
	return preview, err
}

// Approve enrols the device that waits under code, once its fingerprint matches. It also reports whether the grant is
// the first one of the role table.
func (d *Desk) Approve(ctx context.Context, code PairingCode, fingerprint Fingerprint) (Enrolment, bool, error) {
	now := d.clock()
	enrolment, first, err := d.store.EnrollDevice(now, func(registry *Registry) (Enrolment, error) {
		sign := func(csr *x509.CertificateRequest, deviceID DeviceID, signedAt, validUntil time.Time) (*x509.Certificate, error) {
			authority, authorityErr := d.gate.LoadOrCreate(ctx, d.store.PrivateDir(), signedAt, rand.Reader, registry.Enrolled())
			if authorityErr != nil {
				return nil, authorityErr
			}
			return authority.SignClientUntil(csr, deviceID, signedAt, validUntil, rand.Reader)
		}
		return registry.Approve(now, code, fingerprint, rand.Reader, sign)
	})
	if err != nil {
		return Enrolment{}, false, err
	}
	slog.Info("device approved", "device", enrolment.Device.ID.String(), "role", enrolment.Role.String())
	return enrolment, first, nil
}

// Deny closes the pairing window that code opened, without granting anything.
func (d *Desk) Deny(code PairingCode) error {
	now := d.clock()
	var closed Window
	err := d.store.UpdateDevices(now, func(registry *Registry) error {
		if registry.Pairing != nil {
			closed = *registry.Pairing
		}
		return registry.Deny(now, code)
	})
	if err != nil {
		return err
	}
	slog.Info("device pairing window closed without a grant", "name", closed.Name, "role", closed.Role.String(), "redeemed", closed.Pending != nil)
	return nil
}

// Revoke ends the pairing of a device.
func (d *Desk) Revoke(deviceID DeviceID) error {
	now := d.clock()
	err := d.store.UpdateDevices(now, func(registry *Registry) error {
		return registry.Revoke(now, deviceID)
	})
	if err != nil {
		return err
	}
	slog.Info("device revoked", "device", deviceID.String(), "role", d.store.RoleNames()[deviceID.Principal().ID])
	return nil
}

// View shows the registry as it is now.
func (d *Desk) View(view func(registry *Registry, now time.Time)) {
	now := d.clock()
	d.store.ViewDevices(func(registry *Registry) { view(registry, now) })
}

// EnrolledIn reports whether the registry that view shows holds a device.
func EnrolledIn(view func(func(*Registry))) bool {
	enrolled := false
	view(func(registry *Registry) { enrolled = registry.Enrolled() })
	return enrolled
}
