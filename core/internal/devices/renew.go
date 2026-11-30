package devices

import (
	"crypto/x509"
	"fmt"
	"time"
)

const (
	renewalWindow     = clientCertValidity / 3
	maxDeviceLifetime = 365 * 24 * time.Hour
)

// CertState is what a device's certificate says about whether it may keep authenticating and whether it is time to renew it.
type CertState uint8

const (
	// CertValid is a certificate that is outside its renewal window.
	CertValid CertState = iota + 1
	// CertRenewalDue is a certificate in its renewal window, which the device should renew.
	CertRenewalDue
	// CertExpired is a certificate past its expiry, which only a new pairing replaces.
	CertExpired
)

// String is the machine name of the certificate state, which the device listing prints as JSON.
func (s CertState) String() string {
	switch s {
	case CertValid:
		return "valid"
	case CertRenewalDue:
		return "renewal_due"
	case CertExpired:
		return "expired"
	}
	return "unknown"
}

// SerialOf is the serial a device record keeps for certificate cert.
func SerialOf(cert *x509.Certificate) string {
	return cert.SerialNumber.Text(serialRadix)
}

// Renewal is a certificate the daemon issued in place of the device's previous one.
type Renewal struct {
	Device      DeviceID
	Certificate *x509.Certificate
}

// RenewalDue reports whether a certificate expiring at expiresAt is in its renewal window at now: the last third of its
// validity, and before its expiry.
func RenewalDue(expiresAt, now time.Time) bool {
	return now.Before(expiresAt) && !now.Before(expiresAt.Add(-renewalWindow))
}

// CertExpiry is when the device's current certificate expires. A record written before expiries were kept takes the
// expiry of the thirty-day certificate it was enrolled with.
func (d Device) CertExpiry() time.Time {
	if d.CertExpiresAt.IsZero() {
		return d.CreatedAt.Add(clientCertValidity)
	}
	return d.CertExpiresAt
}

// LifetimeEndsAt is when the device's pairing ends, a year after it was paired. No renewal runs a certificate past it, so
// a device whose pairing has ended must pair again.
func (d Device) LifetimeEndsAt() time.Time {
	return d.CreatedAt.Add(maxDeviceLifetime)
}

// LifetimeNearing reports whether the device's pairing is in its last renewal window at now.
func (d Device) LifetimeNearing(now time.Time) bool {
	return RenewalDue(d.LifetimeEndsAt(), now)
}

// CertStateAt reports the state of the device's certificate at now.
func (d Device) CertStateAt(now time.Time) CertState {
	expiry := d.CertExpiry()
	switch {
	case !now.Before(expiry):
		return CertExpired
	case RenewalDue(expiry, now):
		return CertRenewalDue
	}
	return CertValid
}

// RenewalAllowed returns the device that a client certificate authenticates, when that certificate is in its renewal
// window at now. It writes nothing, so a refused attempt leaves the record as it was.
func (r *Registry) RenewalAllowed(now time.Time, client VerifiedClient) (DeviceID, error) {
	deviceID, _, err := r.Authenticate(client, now)
	if err != nil {
		return DeviceID{}, err
	}
	if !RenewalDue(client.cert.NotAfter, now) {
		return DeviceID{}, ErrRenewalNotDue
	}
	return deviceID, nil
}

// Renew certifies the key of a request the device sends over its own valid certificate, while that certificate is in its
// renewal window. The new certificate replaces the old one in the record, so the old one stops authenticating.
func (r *Registry) Renew(now time.Time, client VerifiedClient, der []byte, sign Signer) (Renewal, error) {
	deviceID, err := r.RenewalAllowed(now, client)
	if err != nil {
		return Renewal{}, err
	}
	if len(der) > maxRequestBytes {
		return Renewal{}, ErrRequestTooLarge
	}
	csr, err := x509.ParseCertificateRequest(der)
	if err != nil {
		return Renewal{}, fmt.Errorf("%w: %w", ErrBadRequest, err)
	}
	if checkErr := checkRequest(csr); checkErr != nil {
		return Renewal{}, checkErr
	}
	idx := r.indexOf(deviceID)
	cert, err := sign(csr, deviceID, now, r.Devices[idx].renewalValidUntil(now))
	if err != nil {
		return Renewal{}, err
	}
	r.Devices[idx].Serial = SerialOf(cert)
	r.Devices[idx].Fingerprint = KeyFingerprint(cert.RawSubjectPublicKeyInfo)
	r.Devices[idx].CertExpiresAt = cert.NotAfter
	r.Devices[idx].LastSeen = now
	return Renewal{Device: deviceID, Certificate: cert}, nil
}

func (d Device) renewalValidUntil(now time.Time) time.Time {
	limit := d.LifetimeEndsAt()
	if next := now.Add(clientCertValidity); next.Before(limit) {
		return next
	}
	return limit
}
