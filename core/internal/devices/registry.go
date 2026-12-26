package devices

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/subtle"
	"crypto/x509"
	"fmt"
	"io"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

const serialRadix = 16

// PairingWindowLength is how long a pairing link stays open after it is opened.
const PairingWindowLength = 10 * time.Minute

const maxPairingAttempts = 5

// InactivityLimit is how long a device may go without connecting before its record expires.
const InactivityLimit = 30 * 24 * time.Hour

const (
	retentionAfterRevocation = 30 * 24 * time.Hour
	retentionAfterExpiry     = 30 * 24 * time.Hour
	maxRequestBytes          = 4096
)

// Registry is the set of devices the daemon has paired, with the pairing window in progress, if any.
type Registry struct {
	Devices []Device `json:"devices,omitempty"`
	Pairing *Window  `json:"pairing,omitempty"`
}

// Platform is the kind of device a pairing declares: a phone or a computer.
type Platform string

const (
	// PlatformComputer is a computer, the platform of every device paired before platforms existed.
	PlatformComputer Platform = "computer"
	// PlatformPhone is a phone or a tablet.
	PlatformPhone Platform = "phone"
)

// ParsePlatform returns the platform named raw, the computer platform when raw is empty.
func ParsePlatform(raw string) (Platform, error) {
	switch Platform(raw) {
	case "":
		return PlatformComputer, nil
	case PlatformComputer, PlatformPhone:
		return Platform(raw), nil
	}
	return "", ErrUnknownPlatform
}

// Window is an open pairing window.
type Window struct {
	Name      string     `json:"name,omitempty"`
	Role      authz.Role `json:"role"`
	Platform  Platform   `json:"platform,omitempty"`
	Salt      []byte     `json:"salt"`
	Digest    []byte     `json:"digest"`
	ExpiresAt time.Time  `json:"expiresAt"`
	Failures  int        `json:"failures,omitempty"`
	Pending   *Request   `json:"pending,omitempty"`
	Issued    []byte     `json:"issued,omitempty"`
}

// Request is a device that redeemed the window's code and waits for an operator.
type Request struct {
	CSR         []byte       `json:"csr"`
	Fingerprint string       `json:"fingerprint"`
	RedeemedAt  time.Time    `json:"redeemedAt"`
	Tailnet     *TailnetNode `json:"tailnet,omitempty"`
}

// TailnetNode is the Tailscale node a device paired from, with the login of the user that owns it.
type TailnetNode struct {
	StableID string `json:"stableId"`
	Login    string `json:"login,omitempty"`
}

// RouteLocal and RouteTailnet name the route by which a device reaches the daemon.
const (
	RouteLocal   = "local"
	RouteTailnet = "tailnet"
)

// RouteOf names the route of a device that comes from node, which is nil outside the tailnet.
func RouteOf(node *TailnetNode) string {
	if node != nil {
		return RouteTailnet
	}
	return RouteLocal
}

// Device is one paired device as the daemon records it.
type Device struct {
	ID            DeviceID     `json:"id"`
	Name          string       `json:"name,omitempty"`
	Platform      Platform     `json:"platform,omitempty"`
	Fingerprint   string       `json:"fingerprint"`
	Serial        string       `json:"serial"`
	CreatedAt     time.Time    `json:"createdAt"`
	LastSeen      time.Time    `json:"lastSeen"`
	CertExpiresAt time.Time    `json:"certExpiresAt,omitempty"`
	Revoked       bool         `json:"revoked,omitempty"`
	RevokedAt     time.Time    `json:"revokedAt,omitempty"`
	Tailnet       *TailnetNode `json:"tailnet,omitempty"`
}

// Status is what a device's record says about whether it may connect.
type Status uint8

const (
	// StatusActive is a device that may connect.
	StatusActive Status = iota + 1
	// StatusExpired is a device that has not connected within InactivityLimit.
	StatusExpired
	// StatusRevoked is a device an operator revoked.
	StatusRevoked
)

// Enrolment is what an approval produced: the new device, the role it was granted and the certificate that the device keeps.
type Enrolment struct {
	Device      Device
	Role        authz.Role
	Fingerprint string
	Certificate *x509.Certificate
}

// Signer certifies the key of a request for the device id, valid from now until validUntil.
type Signer func(csr *x509.CertificateRequest, deviceID DeviceID, now, validUntil time.Time) (*x509.Certificate, error)

// String is the machine name of the status, which the device listing prints as JSON.
func (s Status) String() string {
	switch s {
	case StatusActive:
		return "active"
	case StatusExpired:
		return "expired"
	case StatusRevoked:
		return "revoked"
	}
	return "unknown"
}

// Kind is the platform of the device, the computer platform for a device paired before platforms existed.
func (d Device) Kind() Platform {
	if d.Platform == "" {
		return PlatformComputer
	}
	return d.Platform
}

// StatusAt reports what the record says at now.
func (d Device) StatusAt(now time.Time) Status {
	switch {
	case d.Revoked:
		return StatusRevoked
	case now.Sub(d.LastSeen) > InactivityLimit:
		return StatusExpired
	}
	return StatusActive
}

// OpenWindow opens a pairing window for a computer that grants role once an operator approves it, and returns the code the operator reads out.
func (r *Registry) OpenWindow(now time.Time, name string, role authz.Role, rnd io.Reader) (PairingCode, error) {
	return r.OpenWindowOn(now, name, role, PlatformComputer, rnd)
}

// OpenWindowOn is OpenWindow for a device of the given platform.
func (r *Registry) OpenWindowOn(now time.Time, name string, role authz.Role, platform Platform, rnd io.Reader) (PairingCode, error) {
	if !authz.Grantable(role) {
		return PairingCode{}, ErrUngrantableRole
	}
	if !validName(name) {
		return PairingCode{}, ErrInvalidName
	}
	if _, err := ParsePlatform(string(platform)); err != nil {
		return PairingCode{}, err
	}
	if r.Pairing != nil && now.Before(r.Pairing.ExpiresAt) {
		return PairingCode{}, ErrPairingOpen
	}
	code, err := NewPairingCode(rnd)
	if err != nil {
		return PairingCode{}, err
	}
	salt, err := newSalt(rnd)
	if err != nil {
		return PairingCode{}, err
	}
	r.Pairing = &Window{
		Name:      name,
		Role:      role,
		Platform:  platform,
		Salt:      salt,
		Digest:    code.digest(salt),
		ExpiresAt: now.Add(PairingWindowLength),
	}
	return code, nil
}

// Redeem takes the window's code and the request of a device that asks to be paired.
func (r *Registry) Redeem(now time.Time, code PairingCode, der []byte) error {
	return r.RedeemFrom(now, code, der, nil)
}

// RedeemFrom is Redeem for a request that came from the Tailscale node, or from no node when node is nil.
func (r *Registry) RedeemFrom(now time.Time, code PairingCode, der []byte, node *TailnetNode) error {
	window, err := r.window(now, code)
	if err != nil {
		return err
	}
	if window.Pending != nil || window.Issued != nil {
		return ErrPairingAlreadyRedeemed
	}
	if len(der) > maxRequestBytes {
		return ErrRequestTooLarge
	}
	csr, err := x509.ParseCertificateRequest(der)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBadRequest, err)
	}
	if checkErr := checkRequest(csr); checkErr != nil {
		return checkErr
	}
	window.Pending = &Request{
		CSR:         append([]byte(nil), der...),
		Fingerprint: ShortFingerprint(csr.RawSubjectPublicKeyInfo),
		RedeemedAt:  now,
		Tailnet:     copyNode(node),
	}
	return nil
}

// Pair is the device side of the pairing: it redeems the code with the request of a device that has no certificate yet,
// or, once an operator has approved the request, hands over the certificate and closes the window. Until then it
// returns ErrAwaitingApproval and the device asks again.
func (r *Registry) Pair(now time.Time, code PairingCode, der []byte) ([]byte, error) {
	return r.PairFrom(now, code, der, nil)
}

// PairFrom is Pair for a device that connects from the Tailscale node, or from no node when node is nil. A request
// that redeems the code from a node keeps that node, which the approved device is then bound to.
func (r *Registry) PairFrom(now time.Time, code PairingCode, der []byte, node *TailnetNode) ([]byte, error) {
	window, err := r.window(now, code)
	if err != nil {
		return nil, err
	}
	if window.Issued != nil {
		return r.handOver(window, der)
	}
	if window.Pending == nil {
		if redeemErr := r.RedeemFrom(now, code, der, node); redeemErr != nil {
			return nil, redeemErr
		}
		return nil, ErrAwaitingApproval
	}
	if !bytes.Equal(window.Pending.CSR, der) {
		return nil, ErrPairingAlreadyRedeemed
	}
	return nil, ErrAwaitingApproval
}

func (r *Registry) handOver(window *Window, der []byte) ([]byte, error) {
	csr, err := x509.ParseCertificateRequest(der)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadRequest, err)
	}
	issued, err := x509.ParseCertificate(window.Issued)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadRequest, err)
	}
	if !bytes.Equal(issued.RawSubjectPublicKeyInfo, csr.RawSubjectPublicKeyInfo) {
		return nil, ErrPairingAlreadyRedeemed
	}
	r.Pairing = nil
	return window.Issued, nil
}

// Preview is what an operator reads before approving: the name and role the window was opened with, and the fingerprint the device shows.
type Preview struct {
	Name        string
	Role        authz.Role
	Fingerprint string
}

// Preview returns the pending request of the window, and signs nothing.
func (r *Registry) Preview(now time.Time, code PairingCode) (Preview, error) {
	window, err := r.window(now, code)
	if err != nil {
		return Preview{}, err
	}
	if window.Pending == nil {
		return Preview{}, ErrNothingPending
	}
	return Preview{Name: window.Name, Role: window.Role, Fingerprint: window.Pending.Fingerprint}, nil
}

// Approve registers the pending device under a fresh identifier and keeps the certificate it signed in the window until the device collects it through Pair.
func (r *Registry) Approve(now time.Time, code PairingCode, fingerprint Fingerprint, rnd io.Reader, sign Signer) (Enrolment, error) {
	window, err := r.window(now, code)
	if err != nil {
		return Enrolment{}, err
	}
	if window.Pending == nil {
		return Enrolment{}, ErrNothingPending
	}
	if !fingerprint.matches(window.Pending.Fingerprint) {
		return Enrolment{}, r.refuse(window, ErrFingerprintMismatch)
	}
	csr, err := x509.ParseCertificateRequest(window.Pending.CSR)
	if err != nil {
		return Enrolment{}, fmt.Errorf("%w: %w", ErrBadRequest, err)
	}
	if checkErr := checkRequest(csr); checkErr != nil {
		return Enrolment{}, checkErr
	}
	deviceID, err := NewDeviceID(rnd)
	if err != nil {
		return Enrolment{}, err
	}
	cert, err := sign(csr, deviceID, now, now.Add(clientCertValidity))
	if err != nil {
		return Enrolment{}, err
	}
	device := Device{
		ID:            deviceID,
		Name:          window.Name,
		Platform:      window.Platform,
		Fingerprint:   KeyFingerprint(cert.RawSubjectPublicKeyInfo),
		Serial:        cert.SerialNumber.Text(serialRadix),
		CertExpiresAt: cert.NotAfter,
		CreatedAt:     now,
		LastSeen:      now,
		Tailnet:       copyNode(window.Pending.Tailnet),
	}
	enrolment := Enrolment{
		Device:      device,
		Role:        window.Role,
		Fingerprint: window.Pending.Fingerprint,
		Certificate: cert,
	}
	r.Devices = append(r.Devices, device)
	window.Pending = nil
	window.Issued = cert.Raw
	return enrolment, nil
}

// Deny closes the window on a right code, so that nothing is granted.
func (r *Registry) Deny(now time.Time, code PairingCode) error {
	if _, err := r.window(now, code); err != nil {
		return err
	}
	r.Pairing = nil
	return nil
}

// Revoke marks a device as revoked, so that its certificate authenticates it no more.
func (r *Registry) Revoke(now time.Time, deviceID DeviceID) error {
	idx := r.indexOf(deviceID)
	if idx < 0 {
		return ErrUnknownDevice
	}
	if !r.Devices[idx].Revoked {
		r.Devices[idx].Revoked = true
		r.Devices[idx].RevokedAt = now
	}
	return nil
}

// Enrolled reports whether a device that is not revoked is paired, which keeps the authority that signed it in place.
func (r *Registry) Enrolled() bool {
	for idx := range r.Devices {
		if !r.Devices[idx].Revoked {
			return true
		}
	}
	return false
}

// Purge removes the devices whose retention is over and returns their identifiers, so their roles can go too.
func (r *Registry) Purge(now time.Time) []DeviceID {
	r.dropExpiredWindow(now)
	kept := make([]Device, 0, len(r.Devices))
	var purged []DeviceID
	for idx := range r.Devices {
		device := &r.Devices[idx]
		if device.retentionOverAt(now) {
			purged = append(purged, device.ID)
			continue
		}
		kept = append(kept, *device)
	}
	r.Devices = kept
	return purged
}

func (r *Registry) dropExpiredWindow(now time.Time) {
	if r.Pairing != nil && r.Pairing.Issued != nil && !now.Before(r.Pairing.ExpiresAt) {
		r.Pairing.Issued = nil
	}
}

func (d Device) retentionOverAt(now time.Time) bool {
	if d.Revoked {
		return now.Sub(d.RevokedAt) > retentionAfterRevocation
	}
	return now.Sub(d.LastSeen) > InactivityLimit+retentionAfterExpiry
}

// Seen records that the device connected at now, which keeps it from expiring.
func (r *Registry) Seen(deviceID DeviceID, now time.Time) error {
	idx := r.indexOf(deviceID)
	if idx < 0 {
		return ErrUnknownDevice
	}
	r.Devices[idx].LastSeen = now
	return nil
}

// Find returns the device with the given id and whether it exists.
func (r *Registry) Find(deviceID DeviceID) (Device, bool) {
	idx := r.indexOf(deviceID)
	if idx < 0 {
		return Device{}, false
	}
	return r.Devices[idx], true
}

// CheckTailnetNode accepts a connection from the Tailscale node stableID only for a device paired from that node. A
// device paired outside the tailnet has no node and is refused on the tailnet route.
func (r *Registry) CheckTailnetNode(deviceID DeviceID, stableID string) error {
	device, found := r.Find(deviceID)
	if !found {
		return ErrUnknownDevice
	}
	if device.Tailnet == nil {
		return ErrOutsideTailnet
	}
	if device.Tailnet.StableID != stableID {
		return ErrTailnetNodeMismatch
	}
	return nil
}

func copyNode(node *TailnetNode) *TailnetNode {
	if node == nil {
		return nil
	}
	copied := *node
	return &copied
}

// Authenticate returns the identifier and principal of the device a verified client certificate names.
func (r *Registry) Authenticate(client VerifiedClient, now time.Time) (DeviceID, authz.Principal, error) {
	cert := client.cert
	if cert == nil {
		return DeviceID{}, authz.Principal{}, ErrUntrustedCertificate
	}
	if now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
		return DeviceID{}, authz.Principal{}, ErrCertificateExpired
	}
	deviceID, err := ParseDeviceID(cert.Subject.CommonName)
	if err != nil {
		return DeviceID{}, authz.Principal{}, fmt.Errorf("%w: %w", ErrUnknownDevice, err)
	}
	device, found := r.Find(deviceID)
	if !found {
		return DeviceID{}, authz.Principal{}, ErrUnknownDevice
	}
	switch device.StatusAt(now) {
	case StatusRevoked:
		return DeviceID{}, authz.Principal{}, ErrDeviceRevoked
	case StatusExpired:
		return DeviceID{}, authz.Principal{}, ErrDeviceExpired
	case StatusActive:
	}
	if cert.SerialNumber.Text(serialRadix) != device.Serial || KeyFingerprint(cert.RawSubjectPublicKeyInfo) != device.Fingerprint {
		return DeviceID{}, authz.Principal{}, ErrCertificateMismatch
	}
	return deviceID, deviceID.Principal(), nil
}

func (r *Registry) window(now time.Time, code PairingCode) (*Window, error) {
	window := r.Pairing
	if window == nil {
		return nil, ErrNoPairingWindow
	}
	if !now.Before(window.ExpiresAt) {
		r.Pairing = nil
		return nil, ErrPairingExpired
	}
	if subtle.ConstantTimeCompare(window.Digest, code.digest(window.Salt)) == 1 {
		return window, nil
	}
	return nil, r.refuse(window, ErrWrongCode)
}

func (r *Registry) refuse(window *Window, reason error) error {
	window.Failures++
	if window.Failures >= maxPairingAttempts {
		r.Pairing = nil
		return ErrTooManyAttempts
	}
	return reason
}

func (r *Registry) indexOf(deviceID DeviceID) int {
	for idx := range r.Devices {
		if r.Devices[idx].ID == deviceID {
			return idx
		}
	}
	return -1
}

func acceptsSignature(algorithm x509.SignatureAlgorithm) bool {
	return algorithm == x509.ECDSAWithSHA256 || algorithm == x509.ECDSAWithSHA384
}

func acceptsCurve(curve elliptic.Curve) bool {
	return curve == elliptic.P256() || curve == elliptic.P384()
}

func checkRequest(csr *x509.CertificateRequest) error {
	if csr == nil {
		return ErrBadRequest
	}
	if !acceptsSignature(csr.SignatureAlgorithm) {
		return ErrUnsupportedSignature
	}
	if err := csr.CheckSignature(); err != nil {
		return fmt.Errorf("%w: %w", ErrBadRequest, err)
	}
	key, isECDSA := csr.PublicKey.(*ecdsa.PublicKey)
	if !isECDSA || !acceptsCurve(key.Curve) {
		return ErrUnsupportedKey
	}
	return nil
}
