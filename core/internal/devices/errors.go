package devices

import (
	"errors"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// ErrMalformedDeviceID reports an identifier NewDeviceID could not have made.
var ErrMalformedDeviceID = clitext.NewMessageError(clitext.DeviceFaultMalformedID)

// ErrMalformedCode reports a pairing code that is not ten characters of the code alphabet.
var ErrMalformedCode = clitext.NewMessageError(clitext.DeviceFaultMalformedCode)

// ErrUngrantableRole reports a role that a device may not be given.
var ErrUngrantableRole = clitext.NewMessageError(clitext.DeviceFaultRole)

// ErrInvalidName reports a device name longer than sixty-four characters or holding one that is not printable.
var ErrInvalidName = clitext.NewMessageError(clitext.DeviceFaultName)

// ErrPairingOpen reports a pairing window that is already open and not yet expired.
var ErrPairingOpen = clitext.NewMessageError(clitext.DeviceFaultWindowOpen)

// ErrNoPairingWindow reports a pairing attempt when no window is open.
var ErrNoPairingWindow = clitext.NewMessageError(clitext.DeviceFaultNoWindow)

// ErrPairingExpired reports a pairing code presented after its window closed by time.
var ErrPairingExpired = clitext.NewMessageError(clitext.DeviceFaultExpired)

// ErrPairingAlreadyRedeemed reports a pairing code presented again after a request already came in with it.
var ErrPairingAlreadyRedeemed = clitext.NewMessageError(clitext.DeviceFaultRedeemed)

// ErrAwaitingApproval reports a device whose request waits for an operator's approval, so it asks again later.
var ErrAwaitingApproval = errors.New("the device request is waiting for an operator to approve it")

// ErrNothingPending reports an approval when no device has redeemed the code.
var ErrNothingPending = clitext.NewMessageError(clitext.DeviceFaultNothingPending)

// ErrWrongCode reports a pairing code that does not match the open window.
var ErrWrongCode = clitext.NewMessageError(clitext.DeviceFaultWrongCode)

// ErrTooManyAttempts reports the wrong code that closed the window.
var ErrTooManyAttempts = clitext.NewMessageError(clitext.DeviceFaultTooMany)

// ErrBadRequest reports a certificate request whose signature does not check out.
var ErrBadRequest = clitext.NewMessageError(clitext.DeviceFaultBadRequest)

// ErrUnsupportedKey reports a device key that is not ECDSA on an accepted curve.
var ErrUnsupportedKey = clitext.NewMessageError(clitext.DeviceFaultUnsupportedKey)

// ErrUnknownDevice reports a certificate naming a device the registry does not hold.
var ErrUnknownDevice = clitext.NewMessageError(clitext.DeviceFaultUnknown)

// ErrDeviceRevoked reports a device an operator revoked.
var ErrDeviceRevoked = clitext.NewMessageError(clitext.DeviceFaultRevoked)

// ErrDeviceExpired reports a device that has not connected for thirty days.
var ErrDeviceExpired = clitext.NewMessageError(clitext.DeviceFaultInactive)

// ErrCertificateExpired reports a client certificate presented outside its validity period.
var ErrCertificateExpired = clitext.NewMessageError(clitext.DeviceFaultCertificateExpired)

// ErrCertificateMismatch reports a client certificate whose serial or key differs from the device record.
var ErrCertificateMismatch = clitext.NewMessageError(clitext.DeviceFaultCertificateMismatch)

// ErrUntrustedCertificate reports a client certificate that the daemon's authority did not issue.
var ErrUntrustedCertificate = clitext.NewMessageError(clitext.DeviceFaultUntrusted)

// ErrAuthorityExpired reports a stored authority certificate past its validity.
var ErrAuthorityExpired = clitext.NewMessageError(clitext.DeviceFaultAuthority)

// ErrAuthorityFiles reports a device authority whose files are missing, partial or unreadable.
var ErrAuthorityFiles = clitext.NewMessageError(clitext.DeviceFaultAuthority)

// ErrAuthorityCurve reports a device authority whose key is not ECDSA P-384, which must be generated again.
var ErrAuthorityCurve = clitext.NewMessageError(clitext.HostFaultAuthorityCurve)

// ErrRandomSource reports that the operating system's random source failed.
var ErrRandomSource = clitext.NewMessageError(clitext.DeviceFaultRandom)

// ErrSigning reports that the authority could not sign a certificate.
var ErrSigning = clitext.NewMessageError(clitext.DeviceFaultSigning)

// ErrUnsupportedSignature reports a certificate request signed with an algorithm other than ECDSA over SHA-256 or SHA-384.
var ErrUnsupportedSignature = clitext.NewMessageError(clitext.DeviceFaultSignature)

// ErrRenewalNotDue reports a renewal asked outside the window in which the device's certificate may be renewed.
var ErrRenewalNotDue = errors.New("the client certificate is not due for renewal")

// ErrMalformedFingerprint reports a short fingerprint that is not sixteen symbols of the pairing alphabet.
var ErrMalformedFingerprint = clitext.NewMessageError(clitext.DeviceFaultMalformedFingerprint)

// ErrFingerprintMismatch reports a fingerprint that does not match the key the device sent.
var ErrFingerprintMismatch = clitext.NewMessageError(clitext.DeviceFaultFingerprint)

// ErrAuthorityMissing reports that the device authority is gone while devices are paired, so nothing is rebuilt.
var ErrAuthorityMissing = clitext.NewMessageError(clitext.DeviceFaultAuthorityMissing)

// ErrRequestTooLarge reports a certificate request larger than any device request can legitimately be.
var ErrRequestTooLarge = clitext.NewMessageError(clitext.DeviceFaultRequestTooLarge)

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
var ErrUnspecifiedHost = clitext.NewMessageError(clitext.DeviceFaultUnspecifiedHost)

// ErrPairingThrottled reports a pairing attempt refused because the daemon limits how often it takes them.
var ErrPairingThrottled = errors.New("the daemon refuses pairing attempts for a while")

// ErrOutsideTailnet reports a device paired outside the tailnet, which the tailnet route therefore refuses.
var ErrOutsideTailnet = errors.New("the device was paired outside the tailnet, so the tailnet route refuses it")

// ErrTailnetNodeMismatch reports a connection from a Tailscale node other than the one the device paired from.
var ErrTailnetNodeMismatch = errors.New("the connection comes from another tailnet node than the one the device paired from")
