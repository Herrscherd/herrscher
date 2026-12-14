package devices

import (
	"errors"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrMalformedDeviceID reports an identifier NewDeviceID could not have made.
var ErrMalformedDeviceID = localized.NewSentinel(clitext.DeviceFaultMalformedID, "malformed device id")

// ErrMalformedCode reports a pairing code that is not ten characters of the code alphabet.
var ErrMalformedCode = localized.NewSentinel(clitext.DeviceFaultMalformedCode, "malformed pairing code")

// ErrUngrantableRole reports a role that a device may not be given.
var ErrUngrantableRole = localized.NewSentinel(clitext.DeviceFaultRole, "a device can only be given a role herrscher grants")

// ErrInvalidName reports a device name longer than sixty-four characters or holding one that is not printable.
var ErrInvalidName = localized.NewSentinel(clitext.DeviceFaultName, "a device name is at most 64 characters and holds no control or non-printable character")

// ErrPairingOpen reports a pairing window that is already open and not yet expired.
var ErrPairingOpen = localized.NewSentinel(clitext.DeviceFaultWindowOpen, "a pairing window is already open")

// ErrNoPairingWindow reports a pairing attempt when no window is open.
var ErrNoPairingWindow = localized.NewSentinel(clitext.DeviceFaultNoWindow, "no pairing window is open")

// ErrPairingExpired reports a pairing code presented after its window closed by time.
var ErrPairingExpired = localized.NewSentinel(clitext.DeviceFaultExpired, "the pairing code has expired")

// ErrPairingAlreadyRedeemed reports a pairing code presented again after a request already came in with it.
var ErrPairingAlreadyRedeemed = localized.NewSentinel(clitext.DeviceFaultRedeemed, "the pairing code was already redeemed")

// ErrAwaitingApproval reports a device whose request waits for an operator's approval, so it asks again later.
var ErrAwaitingApproval = errors.New("the device request is waiting for an operator to approve it")

// ErrNothingPending reports an approval when no device has redeemed the code.
var ErrNothingPending = localized.NewSentinel(clitext.DeviceFaultNothingPending, "no device is waiting for approval")

// ErrWrongCode reports a pairing code that does not match the open window.
var ErrWrongCode = localized.NewSentinel(clitext.DeviceFaultWrongCode, "the pairing code is wrong")

// ErrTooManyAttempts reports the wrong code that closed the window.
var ErrTooManyAttempts = localized.NewSentinel(clitext.DeviceFaultTooMany, "too many wrong pairing codes: the window is closed")

// ErrBadRequest reports a certificate request whose signature does not check out.
var ErrBadRequest = localized.NewSentinel(clitext.DeviceFaultBadRequest, "the certificate request is not valid")

// ErrUnsupportedKey reports a device key that is not ECDSA on an accepted curve.
var ErrUnsupportedKey = localized.NewSentinel(clitext.DeviceFaultUnsupportedKey, "the device key must be an ECDSA P-256 key")

// ErrUnknownDevice reports a certificate naming a device the registry does not hold.
var ErrUnknownDevice = localized.NewSentinel(clitext.DeviceFaultUnknown, "unknown device")

// ErrDeviceRevoked reports a device an operator revoked.
var ErrDeviceRevoked = localized.NewSentinel(clitext.DeviceFaultRevoked, "the device is revoked")

// ErrDeviceExpired reports a device that has not connected for thirty days.
var ErrDeviceExpired = localized.NewSentinel(clitext.DeviceFaultInactive, "the device has not connected for thirty days")

// ErrCertificateExpired reports a client certificate presented outside its validity period.
var ErrCertificateExpired = localized.NewSentinel(clitext.DeviceFaultCertificateExpired, "the client certificate is outside its validity period")

// ErrCertificateMismatch reports a client certificate whose serial or key differs from the device record.
var ErrCertificateMismatch = localized.NewSentinel(clitext.DeviceFaultCertificateMismatch, "the client certificate does not match the device record")

// ErrUntrustedCertificate reports a client certificate that the daemon's authority did not issue.
var ErrUntrustedCertificate = localized.NewSentinel(clitext.DeviceFaultUntrusted, "the client certificate was not issued by this daemon")

// ErrAuthorityExpired reports a stored authority certificate past its validity.
var ErrAuthorityExpired = localized.NewSentinel(clitext.DeviceFaultAuthority, "the device authority certificate has expired")

// ErrAuthorityFiles reports a device authority whose files are missing, partial or unreadable.
var ErrAuthorityFiles = localized.NewSentinel(clitext.DeviceFaultAuthority, "the device authority files are missing or unreadable")

// ErrAuthorityCurve reports a device authority whose key is not ECDSA P-384, which must be generated again.
var ErrAuthorityCurve = localized.NewSentinel(clitext.HostFaultAuthorityCurve, "the device authority key is not ECDSA P-384: revoke each paired device, then restart the daemon")

// ErrRandomSource reports that the operating system's random source failed.
var ErrRandomSource = localized.NewSentinel(clitext.DeviceFaultRandom, "the operating system's random source failed")

// ErrSigning reports that the authority could not sign a certificate.
var ErrSigning = localized.NewSentinel(clitext.DeviceFaultSigning, "the device certificate could not be signed")

// ErrUnsupportedSignature reports a certificate request signed with an algorithm other than ECDSA over SHA-256 or SHA-384.
var ErrUnsupportedSignature = localized.NewSentinel(clitext.DeviceFaultSignature, "the certificate request must be signed with ECDSA and SHA-256 or SHA-384")

// ErrRenewalNotDue reports a renewal asked outside the window in which the device's certificate may be renewed.
var ErrRenewalNotDue = errors.New("the client certificate is not due for renewal")

// ErrMalformedFingerprint reports a short fingerprint that is not sixteen symbols of the pairing alphabet.
var ErrMalformedFingerprint = localized.NewSentinel(clitext.DeviceFaultMalformedFingerprint, "malformed fingerprint")

// ErrFingerprintMismatch reports a fingerprint that does not match the key the device sent.
var ErrFingerprintMismatch = localized.NewSentinel(clitext.DeviceFaultFingerprint, "the fingerprint does not match the one the device shows: nothing was signed")

// ErrAuthorityMissing reports that the device authority is gone while devices are paired, so nothing is rebuilt.
var ErrAuthorityMissing = localized.NewSentinel(clitext.DeviceFaultAuthorityMissing, "the device authority is missing although devices are paired: nothing was rebuilt")

// ErrRequestTooLarge reports a certificate request larger than any device request can legitimately be.
var ErrRequestTooLarge = localized.NewSentinel(clitext.DeviceFaultRequestTooLarge, "the certificate request is too large")

// ErrMalformedRequest reports a request line the daemon could not read as a device request.
var ErrMalformedRequest = errors.New("the daemon refused a malformed request")

// ErrForbiddenVerb reports a verb that the device's role does not run.
var ErrForbiddenVerb = errors.New("this device may not run that verb")

// ErrNoSuchChannel reports a channel name the daemon does not serve to devices.
var ErrNoSuchChannel = errors.New("the daemon has no such channel")

// ErrDaemonRefused reports a connection the daemon refused without a reason it names.
var ErrDaemonRefused = errors.New("the daemon refused the connection")

// ErrReplyMalformed reports a reply from the daemon that does not decode.
var ErrReplyMalformed = errors.New("the daemon's reply is malformed")

// ErrMalformedPin reports an authority pin that is not 32 bytes of hexadecimal.
var ErrMalformedPin = errors.New("malformed authority pin")

// ErrAuthorityPinMismatch reports a daemon whose authority does not carry the pin the device was given.
var ErrAuthorityPinMismatch = errors.New("the daemon's authority does not match the pin the device was given")

// ErrDaemonUnverified reports a daemon certificate that does not chain to its authority for the host the device dialled.
var ErrDaemonUnverified = errors.New("the daemon's certificate does not verify for the address the device dialled")

// ErrUnspecifiedHost reports a listen address without a host, or with an unspecified one such as 0.0.0.0 or ::.
var ErrUnspecifiedHost = localized.NewSentinel(clitext.DeviceFaultUnspecifiedHost, "the device listener needs the host devices reach, not an empty or unspecified address")

// ErrPairingThrottled reports a pairing attempt refused because the daemon limits how often it takes them.
var ErrPairingThrottled = errors.New("the daemon refuses pairing attempts for a while")

// ErrOutsideTailnet reports a device paired outside the tailnet, which the tailnet route therefore refuses.
var ErrOutsideTailnet = errors.New("the device was paired outside the tailnet, so the tailnet route refuses it")

// ErrTailnetNodeMismatch reports a connection from a Tailscale node other than the one the device paired from.
var ErrTailnetNodeMismatch = errors.New("the connection comes from another tailnet node than the one the device paired from")
