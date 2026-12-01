package devices

import (
	"crypto/x509"
	"errors"
	"slices"
)

// The common names the daemon writes into the certificates it serves and signs.
const (
	// DaemonCommonName is the subject of the server certificate of a daemon.
	DaemonCommonName = "herrscher daemon"
	// AuthorityCommonName is the subject of the self-signed authority that signs the device certificates.
	AuthorityCommonName = "herrscher device authority"
)

const daemonChainLength = 2

// ErrNotDaemonChain reports a certificate chain that a herrscher daemon does not serve.
var ErrNotDaemonChain = errors.New("the certificate chain is not the one a herrscher daemon serves")

// DaemonAuthority returns the authority that signed the server certificate at the head of a chain served by a
// herrscher daemon: the leaf must be the daemon's server certificate, and the second certificate the authority
// that signed it. Any other chain is ErrNotDaemonChain.
func DaemonAuthority(chain []*x509.Certificate) (*x509.Certificate, error) {
	if len(chain) < daemonChainLength {
		return nil, ErrNotDaemonChain
	}
	leaf, authority := chain[0], chain[1]
	if leaf.IsCA || leaf.Subject.CommonName != DaemonCommonName || !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageServerAuth) {
		return nil, ErrNotDaemonChain
	}
	if !authority.IsCA || authority.Subject.CommonName != AuthorityCommonName {
		return nil, ErrNotDaemonChain
	}
	if authority.CheckSignatureFrom(authority) != nil || leaf.CheckSignatureFrom(authority) != nil {
		return nil, ErrNotDaemonChain
	}
	return authority, nil
}
