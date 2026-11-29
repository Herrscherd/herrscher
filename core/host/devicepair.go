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

	"github.com/Herrscherd/herrscher/core/internal/devices"
)

const devicePairRetry = 2 * time.Second

// DeviceCredentials is what a paired device keeps: its client certificate with the key that the certificate names, and
// the authority that signed the certificate and that the daemon's listener presents.
type DeviceCredentials struct {
	Certificate tls.Certificate
	Authority   *x509.CertPool
}

// PairDevice asks the daemon listening at addr to pair the device whose key is key, with the code that the operator
// read out. It asks again until the operator approves the request or ctx ends, then returns the certificate the daemon
// signed. The daemon's certificate is not verified at this step, since the device does not hold the authority yet: the
// code the operator typed is the only secret of the exchange.
func PairDevice(ctx context.Context, addr string, code devices.PairingCode, key *ecdsa.PrivateKey) (DeviceCredentials, error) {
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "herrscher device"}}, key)
	if err != nil {
		return DeviceCredentials{}, err
	}
	hello := deviceHello{Code: code.String(), CSR: csr}
	for {
		reply, err := exchangePairing(ctx, addr, hello)
		if err != nil {
			return DeviceCredentials{}, err
		}
		switch reply.Status {
		case deviceStatusIssued:
			return credentialsFrom(reply, key)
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
	stopClose := closeOnDone(ctx, raw)
	reader, reply, err := sendDeviceHello(raw, deviceHello{Channel: channel})
	stopClose()
	if err != nil {
		closeRead(raw)
		return nil, err
	}
	if reply.Status != deviceStatusOpen {
		closeRead(raw)
		return nil, reasonError(reply.Reason)
	}
	return bufferedConn{Conn: raw, reader: reader}, nil
}

func exchangePairing(ctx context.Context, addr string, hello deviceHello) (deviceReply, error) {
	raw, err := (&tls.Dialer{Config: pairingTLSConfig()}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return deviceReply{}, err
	}
	defer closeRead(raw)
	stopClose := closeOnDone(ctx, raw)
	defer stopClose()
	_, reply, err := sendDeviceHello(raw, hello)
	return reply, err
}

func pairingTLSConfig() *tls.Config {
	return &tls.Config{
		InsecureSkipVerify: true,
		MinVersion:         tls.VersionTLS13,
	}
}

func deviceClientTLS(credentials DeviceCredentials) *tls.Config {
	return &tls.Config{
		Certificates: []tls.Certificate{credentials.Certificate},
		RootCAs:      credentials.Authority,
		MinVersion:   tls.VersionTLS13,
	}
}

func credentialsFrom(reply deviceReply, key *ecdsa.PrivateKey) (DeviceCredentials, error) {
	leaf, err := x509.ParseCertificate(reply.Certificate)
	if err != nil {
		return DeviceCredentials{}, errors.Join(devices.ErrReplyMalformed, err)
	}
	authority, err := x509.ParseCertificate(reply.Authority)
	if err != nil {
		return DeviceCredentials{}, errors.Join(devices.ErrReplyMalformed, err)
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
