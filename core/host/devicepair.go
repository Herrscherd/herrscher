package host

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"net"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/openconn"

	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/tlspolicy"
)

const devicePairRetry = 2 * time.Second

// DeviceCredentials is what a paired device keeps: its client certificate with the key that the certificate names, and
// the authority that signed the certificate and that the daemon's listener presents.
type DeviceCredentials struct {
	Certificate tls.Certificate
	Authority   *x509.CertPool
}

// PairDevice pairs the device with the daemon at addr whose authority carries pin, and returns its credentials.
func PairDevice(ctx context.Context, addr string, code devices.PairingCode, pin devices.AuthorityPin, key *ecdsa.PrivateKey) (DeviceCredentials, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return DeviceCredentials{}, err
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "herrscher device"}}, key)
	if err != nil {
		return DeviceCredentials{}, err
	}
	hello := deviceHello{Code: code.String(), CSR: csr}
	for {
		reply, err := exchangePairing(ctx, addr, host, pin, hello)
		if err != nil {
			return DeviceCredentials{}, err
		}
		switch reply.Status {
		case deviceStatusIssued:
			return credentialsFrom(reply, pin, key, time.Now())
		case deviceStatusPending:
		default:
			return DeviceCredentials{}, reasonError(reply.Reason)
		}
		if err := sleepFor(ctx, devicePairRetry); err != nil {
			return DeviceCredentials{}, err
		}
	}
}

// DialDevice connects to the daemon listening at addr with the device's credentials and opens channel, which is
// DeviceChannelCommand or DeviceChannelEvents. The returned connection speaks the same protocol as the daemon's unix
// sockets: a command is one JSON line and its answer one JSON line, and an events channel streams JSON lines.
func DialDevice(ctx context.Context, addr string, credentials DeviceCredentials, channel string) (net.Conn, error) {
	raw, err := (&tls.Dialer{Config: deviceClientTLS(credentials)}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	stopClose := openconn.CloseOnDone(ctx, raw)
	reader, reply, err := sendDeviceHello(raw, deviceHello{Channel: channel})
	stopClose()
	if err != nil {
		obs.CloseRead(raw)
		return nil, err
	}
	if reply.Status != deviceStatusOpen {
		obs.CloseRead(raw)
		return nil, reasonError(reply.Reason)
	}
	return bufferedConn{Conn: raw, reader: reader}, nil
}

func exchangePairing(ctx context.Context, addr, host string, pin devices.AuthorityPin, hello deviceHello) (deviceReply, error) {
	raw, err := (&tls.Dialer{Config: pairingTLSConfig(pin, host)}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return deviceReply{}, err
	}
	defer obs.CloseRead(raw)
	stopClose := openconn.CloseOnDone(ctx, raw)
	defer stopClose()
	_, reply, err := sendDeviceHello(raw, hello)
	return reply, err
}

func deviceClientTLS(credentials DeviceCredentials) *tls.Config {
	config := tlspolicy.Herrscher()
	config.Certificates = []tls.Certificate{credentials.Certificate}
	config.RootCAs = credentials.Authority
	return config
}

// RenewDevice asks the daemon at addr, which carries pin, for a new client certificate over the device's current one, for
// the key given. The daemon refuses the renewal unless the current certificate is in its renewal window.
func RenewDevice(ctx context.Context, addr string, pin devices.AuthorityPin, credentials DeviceCredentials, key *ecdsa.PrivateKey) (DeviceCredentials, error) {
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "herrscher device"}}, key)
	if err != nil {
		return DeviceCredentials{}, err
	}
	return renewWith(ctx, addr, pin, credentials, key, csr)
}

func renewWith(ctx context.Context, addr string, pin devices.AuthorityPin, credentials DeviceCredentials, key *ecdsa.PrivateKey, csr []byte) (DeviceCredentials, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return DeviceCredentials{}, err
	}
	raw, err := (&tls.Dialer{Config: renewalTLSConfig(pin, host, credentials.Certificate)}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return DeviceCredentials{}, err
	}
	defer obs.CloseRead(raw)
	stopClose := openconn.CloseOnDone(ctx, raw)
	defer stopClose()
	_, reply, err := sendDeviceHello(raw, deviceHello{Channel: DeviceChannelRenew, CSR: csr})
	if err != nil {
		return DeviceCredentials{}, err
	}
	if reply.Status != deviceStatusIssued {
		return DeviceCredentials{}, reasonError(reply.Reason)
	}
	return credentialsFrom(reply, pin, key, time.Now())
}

// RenewalDue reports whether the device's certificate is in its renewal window at now, so that the device should renew it.
func (c DeviceCredentials) RenewalDue(now time.Time) bool {
	return c.Certificate.Leaf != nil && devices.RenewalDue(c.Certificate.Leaf.NotAfter, now)
}

func credentialsFrom(reply deviceReply, pin devices.AuthorityPin, key *ecdsa.PrivateKey, now time.Time) (DeviceCredentials, error) {
	leaf, err := x509.ParseCertificate(reply.Certificate)
	if err != nil {
		return DeviceCredentials{}, errors.Join(devices.ErrReplyMalformed, err)
	}
	authority, err := x509.ParseCertificate(reply.Authority)
	if err != nil {
		return DeviceCredentials{}, errors.Join(devices.ErrReplyMalformed, err)
	}
	if !pin.Matches(authority) {
		return DeviceCredentials{}, devices.ErrAuthorityPinMismatch
	}
	publicKey, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return DeviceCredentials{}, err
	}
	if err := devices.VerifyIssued(authority, leaf, publicKey, now); err != nil {
		return DeviceCredentials{}, err
	}
	roots := x509.NewCertPool()
	roots.AddCert(authority)
	return DeviceCredentials{
		Certificate: tls.Certificate{Certificate: [][]byte{leaf.Raw}, PrivateKey: key, Leaf: leaf},
		Authority:   roots,
	}, nil
}

func sleepFor(ctx context.Context, wait time.Duration) error {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
