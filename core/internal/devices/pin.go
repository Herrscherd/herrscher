package devices

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	pinBytes      = sha256.Size
	pinGroupWidth = 4
)

// AuthorityPin is the SHA-256 of the public key of the device authority. The daemon shows it next to the pairing code,
// and the device keeps it to accept only a daemon whose authority carries that key. The authority is the pinned part
// rather than the server certificate because the server certificate is reissued when the listen address changes and
// at each yearly renewal, while the authority keeps its key for five years and signs every device certificate.
type AuthorityPin struct {
	sum [pinBytes]byte
}

// PinOf is the pin of an authority certificate.
func PinOf(authority *x509.Certificate) AuthorityPin {
	return AuthorityPin{sum: sha256.Sum256(authority.RawSubjectPublicKeyInfo)}
}

// ParseAuthorityPin reads a pin an operator typed. It accepts either case, with or without the spaces, colons and
// dashes that String writes.
func ParseAuthorityPin(text string) (AuthorityPin, error) {
	raw, err := hex.DecodeString(strings.NewReplacer(" ", "", ":", "", "-", "").Replace(text))
	if err != nil || len(raw) != pinBytes {
		return AuthorityPin{}, ErrMalformedPin
	}
	var pin AuthorityPin
	copy(pin.sum[:], raw)
	return pin, nil
}

// String writes the pin as hexadecimal in groups of four, the form an operator reads out and types on the device.
func (p AuthorityPin) String() string {
	encoded := hex.EncodeToString(p.sum[:])
	groups := make([]string, 0, len(encoded)/pinGroupWidth)
	for start := 0; start < len(encoded); start += pinGroupWidth {
		groups = append(groups, encoded[start:start+pinGroupWidth])
	}
	return strings.Join(groups, " ")
}

// Matches reports whether authority carries the key the pin names.
func (p AuthorityPin) Matches(authority *x509.Certificate) bool {
	if authority == nil {
		return false
	}
	other := PinOf(authority)
	return subtle.ConstantTimeCompare(p.sum[:], other.sum[:]) == 1
}

// VerifyDaemon checks the chain a daemon presented on the pairing connection. The presented list is the daemon's
// certificate followed by the authority that signed it. One of the authorities must match pin, and the daemon's
// certificate must chain to it for host at now. It returns the matching authority.
func VerifyDaemon(pin AuthorityPin, host string, presented []*x509.Certificate, now time.Time) (*x509.Certificate, error) {
	if len(presented) == 0 {
		return nil, ErrDaemonUnverified
	}
	var authority *x509.Certificate
	for _, candidate := range presented[1:] {
		if pin.Matches(candidate) {
			authority = candidate
			break
		}
	}
	if authority == nil {
		return nil, ErrAuthorityPinMismatch
	}
	roots := x509.NewCertPool()
	roots.AddCert(authority)
	_, err := presented[0].Verify(x509.VerifyOptions{
		Roots:       roots,
		DNSName:     host,
		CurrentTime: now,
		KeyUsages:   []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDaemonUnverified, err)
	}
	return authority, nil
}

// VerifyIssued checks the client certificate a daemon returned for a device: it is signed by authority, valid at now,
// usable for client authentication, and certifies the public key the device requested.
func VerifyIssued(authority, leaf *x509.Certificate, publicKey []byte, now time.Time) error {
	if err := leaf.CheckSignatureFrom(authority); err != nil {
		return fmt.Errorf("%w: %w", ErrUntrustedCertificate, err)
	}
	if now.Before(leaf.NotBefore) || now.After(leaf.NotAfter) {
		return ErrCertificateExpired
	}
	if !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageClientAuth) {
		return ErrUntrustedCertificate
	}
	if !bytes.Equal(leaf.RawSubjectPublicKeyInfo, publicKey) {
		return ErrCertificateMismatch
	}
	return nil
}
