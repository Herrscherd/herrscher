package devices

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/filelock"
)

const (
	clientCertValidity = 30 * 24 * time.Hour
	authorityValidity  = 5 * 365 * 24 * time.Hour
	serverCertValidity = 365 * 24 * time.Hour
	secretDirName      = "devices"
	privateDirMode     = 0o700
	privateFileMode    = 0o600
	authorityCertFile  = "authority-cert.pem"
	authorityKeyFile   = "authority-key.pem"
	serverCertFile     = "server-cert.pem"
	serverKeyFile      = "server-key.pem"
	serialBytes        = 16
	authorityLockFile  = "authority.lock"
	temporarySuffix    = ".tmp-"
	serialTopBitMask   = 0x7f
	clockSkew          = time.Minute
	pemECKey           = "EC PRIVATE KEY"
	pemCertificate     = "CERTIFICATE"
)

// Authority is the daemon's own certificate authority.
type Authority struct {
	caCert              *x509.Certificate
	caKey               *ecdsa.PrivateKey
	replacedLegacyCurve bool
}

// ReplacedLegacyCurve reports whether loading this authority replaced a P-256 one, which no device was paired with.
func (a *Authority) ReplacedLegacyCurve() bool {
	return a.replacedLegacyCurve
}

// AuthorityGate serialises the creation and loading of the authority across the goroutines of one process, so
// two approvals that race on a missing authority cannot each write a key and a certificate that do not match.
// It does not replace the state lock: a caller that enrolls a device loads the authority while it holds the
// registry, so other state operations wait for that disk work. Its zero value is ready to use.
type AuthorityGate struct {
	once sync.Once
	turn chan struct{}
}

// LoadOrCreate loads the authority kept under stateDir, or creates it. It waits for the gate's turn for the
// goroutines of this process and an exclusive lock file for the other processes, a one-off command included. A
// cancelled ctx ends the wait in either.
func (g *AuthorityGate) LoadOrCreate(ctx context.Context, stateDir string, now time.Time, rnd io.Reader, enrolled bool) (*Authority, error) {
	var authority *Authority
	err := g.locked(ctx, stateDir, func(dir string) error {
		var loadErr error
		authority, loadErr = loadOrCreateAuthority(dir, now, rnd, enrolled)
		return loadErr
	})
	return authority, err
}

// LoadListener loads or creates the authority, then the server certificate for hosts, reissued when it does not name every host.
func (g *AuthorityGate) LoadListener(ctx context.Context, stateDir string, now time.Time, rnd io.Reader, enrolled bool, hosts []string) (*Authority, tls.Certificate, error) {
	for _, host := range hosts {
		if unspecifiedHost(host) {
			return nil, tls.Certificate{}, ErrUnspecifiedHost
		}
	}
	var authority *Authority
	var server tls.Certificate
	err := g.locked(ctx, stateDir, func(dir string) error {
		var loadErr error
		authority, loadErr = loadOrCreateAuthority(dir, now, rnd, enrolled)
		if loadErr != nil {
			return loadErr
		}
		var serverErr error
		server, serverErr = loadOrIssueServerCertificate(dir, authority, hosts, now, rnd)
		return serverErr
	})
	return authority, server, err
}

func (g *AuthorityGate) locked(ctx context.Context, stateDir string, work func(dir string) error) error {
	g.once.Do(func() { g.turn = make(chan struct{}, 1) })
	select {
	case g.turn <- struct{}{}:
	case <-ctx.Done():
		return fmt.Errorf("%w: %w", ErrAuthorityFiles, ctx.Err())
	}
	defer func() { <-g.turn }()
	dir := secretDir(stateDir)
	if err := prepareSecretDir(dir); err != nil {
		return err
	}
	release, err := filelock.Acquire(ctx, filepath.Join(dir, authorityLockFile))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrAuthorityFiles, err)
	}
	defer release()
	if err := sweepTemporaries(dir); err != nil {
		return err
	}
	return work(dir)
}

func unspecifiedHost(host string) bool {
	ip := net.ParseIP(host)
	return host == "" || (ip != nil && ip.IsUnspecified())
}

func sweepTemporaries(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrAuthorityFiles, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.Contains(entry.Name(), temporarySuffix) {
			continue
		}
		if err := removeTemporary(filepath.Join(dir, entry.Name())); err != nil {
			return fmt.Errorf("%w: %w", ErrAuthorityFiles, err)
		}
	}
	return nil
}

func secretDir(stateDir string) string {
	return filepath.Join(stateDir, secretDirName)
}

func prepareSecretDir(dir string) error {
	if err := os.MkdirAll(dir, privateDirMode); err != nil {
		return fmt.Errorf("%w: %w", ErrAuthorityFiles, err)
	}
	if err := os.Chmod(dir, privateDirMode); err != nil {
		return fmt.Errorf("%w: %w", ErrAuthorityFiles, err)
	}
	return nil
}

// VerifiedClient is a client certificate the authority has checked.
type VerifiedClient struct {
	cert *x509.Certificate
}

type pairState uint8

const (
	pairAbsent pairState = iota + 1
	pairComplete
	pairPartial
)

func loadOrCreateAuthority(dir string, now time.Time, rnd io.Reader, enrolled bool) (*Authority, error) {
	caCert, caKey, replaced, err := loadOrCreateAuthorityCertificate(dir, now, rnd, enrolled)
	if err != nil {
		return nil, err
	}
	if now.After(caCert.NotAfter) {
		return nil, ErrAuthorityExpired
	}
	return &Authority{caCert: caCert, caKey: caKey, replacedLegacyCurve: replaced}, nil
}

// SignClient certifies the key of a device's request for the identifier deviceID, for thirty days from now.
func (a *Authority) SignClient(csr *x509.CertificateRequest, deviceID DeviceID, now time.Time, rnd io.Reader) (*x509.Certificate, error) {
	return a.SignClientUntil(csr, deviceID, now, now.Add(clientCertValidity), rnd)
}

// SignClientUntil certifies the key of a device's request for the identifier deviceID, from now until validUntil.
func (a *Authority) SignClientUntil(csr *x509.CertificateRequest, deviceID DeviceID, now, validUntil time.Time, rnd io.Reader) (*x509.Certificate, error) {
	if err := checkRequest(csr); err != nil {
		return nil, err
	}
	serial, err := randomSerial(rnd)
	if err != nil {
		return nil, err
	}
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: deviceID.String()},
		NotBefore:             now.Add(-clockSkew),
		NotAfter:              validUntil,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		IsCA:                  false,
	}
	der, err := x509.CreateCertificate(rnd, template, a.caCert, csr.PublicKey, a.caKey)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSigning, err)
	}
	return x509.ParseCertificate(der)
}

// VerifyClient checks that a client certificate chains to this authority for client authentication at now.
func (a *Authority) VerifyClient(cert *x509.Certificate, now time.Time) (VerifiedClient, error) {
	if cert == nil {
		return VerifiedClient{}, ErrUntrustedCertificate
	}
	_, err := cert.Verify(a.clientVerifyOptions(now))
	switch {
	case err == nil:
		return VerifiedClient{cert: cert}, nil
	case a.chainsOutsideValidity(cert, err):
		return VerifiedClient{}, fmt.Errorf("%w: %w", ErrCertificateExpired, err)
	default:
		return VerifiedClient{}, fmt.Errorf("%w: %w", ErrUntrustedCertificate, err)
	}
}

func (a *Authority) clientVerifyOptions(instant time.Time) x509.VerifyOptions {
	return x509.VerifyOptions{
		Roots:       a.ClientPool(),
		CurrentTime: instant,
		KeyUsages:   []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
}

func (a *Authority) chainsOutsideValidity(cert *x509.Certificate, verifyErr error) bool {
	var invalid x509.CertificateInvalidError
	if !errors.As(verifyErr, &invalid) || invalid.Reason != x509.Expired || invalid.Cert == nil {
		return false
	}
	if !bytes.Equal(invalid.Cert.Raw, cert.Raw) {
		return false
	}
	_, err := cert.Verify(a.clientVerifyOptions(cert.NotBefore))
	return err == nil
}

// ClientPool is the pool of the authority's own certificate, the roots a client certificate must chain to.
func (a *Authority) ClientPool() *x509.CertPool {
	roots := x509.NewCertPool()
	roots.AddCert(a.caCert)
	return roots
}

// AuthorityCertificate is the certificate of the authority, which a device keeps to verify the daemon.
func (a *Authority) AuthorityCertificate() *x509.Certificate {
	return a.caCert
}

func loadOrCreateAuthorityCertificate(dir string, now time.Time, rnd io.Reader, enrolled bool) (*x509.Certificate, *ecdsa.PrivateKey, bool, error) {
	certPath := filepath.Join(dir, authorityCertFile)
	keyPath := filepath.Join(dir, authorityKeyFile)
	state, err := pairStateOf(certPath, keyPath)
	if err != nil {
		return nil, nil, false, err
	}
	switch {
	case state == pairComplete:
		pairCert, pairKey, readErr := readPair(certPath, keyPath)
		if readErr != nil {
			return nil, nil, false, readErr
		}
		if pairKey.Curve == elliptic.P384() {
			return pairCert, pairKey, false, nil
		}
		if enrolled {
			return nil, nil, false, fmt.Errorf("%w: %s", ErrAuthorityCurve, pairKey.Curve.Params().Name)
		}
		cert, key, createErr := createAuthorityCertificate(now, rnd, certPath, keyPath)
		return cert, key, true, createErr
	case state == pairAbsent && enrolled:
		return nil, nil, false, ErrAuthorityMissing
	case state == pairPartial && enrolled:
		return nil, nil, false, ErrAuthorityFiles
	}
	cert, key, err := createAuthorityCertificate(now, rnd, certPath, keyPath)
	return cert, key, false, err
}

func loadOrIssueServerCertificate(dir string, authority *Authority, hosts []string, now time.Time, rnd io.Reader) (tls.Certificate, error) {
	certPath := filepath.Join(dir, serverCertFile)
	keyPath := filepath.Join(dir, serverKeyFile)
	state, err := pairStateOf(certPath, keyPath)
	if err != nil {
		return tls.Certificate{}, err
	}
	if state == pairComplete {
		server, key, readErr := readPair(certPath, keyPath)
		if readErr == nil && now.Before(server.NotAfter) && server.CheckSignatureFrom(authority.caCert) == nil && namesAll(server, hosts) {
			return serverTLS(server, key, authority.caCert), nil
		}
	}
	server, key, err := issueServerCertificate(authority.caCert, authority.caKey, hosts, now, rnd, certPath, keyPath)
	if err != nil {
		return tls.Certificate{}, err
	}
	return serverTLS(server, key, authority.caCert), nil
}

func serverTLS(leaf *x509.Certificate, key *ecdsa.PrivateKey, authority *x509.Certificate) tls.Certificate {
	return tls.Certificate{
		Certificate: [][]byte{leaf.Raw, authority.Raw},
		PrivateKey:  key,
		Leaf:        leaf,
	}
}

func pairStateOf(certPath, keyPath string) (pairState, error) {
	_, certErr := os.Stat(certPath)
	_, keyErr := os.Stat(keyPath)
	certMissing := errors.Is(certErr, fs.ErrNotExist)
	keyMissing := errors.Is(keyErr, fs.ErrNotExist)
	switch {
	case certMissing && keyMissing:
		return pairAbsent, nil
	case certErr == nil && keyErr == nil:
		return pairComplete, nil
	case certErr != nil && !certMissing:
		return 0, fmt.Errorf("%w: %w", ErrAuthorityFiles, certErr)
	case keyErr != nil && !keyMissing:
		return 0, fmt.Errorf("%w: %w", ErrAuthorityFiles, keyErr)
	}
	return pairPartial, nil
}

func readPair(certPath, keyPath string) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	certPEM, err := os.ReadFile(filepath.Clean(certPath))
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrAuthorityFiles, err)
	}
	keyPEM, err := os.ReadFile(filepath.Clean(keyPath))
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrAuthorityFiles, err)
	}
	cert, err := parseCertificatePEM(certPEM)
	if err != nil {
		return nil, nil, err
	}
	key, err := parseKeyPEM(keyPEM)
	if err != nil {
		return nil, nil, err
	}
	return cert, key, nil
}

func createAuthorityCertificate(now time.Time, rnd io.Reader, certPath, keyPath string) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	key, err := ecdsa.GenerateKey(elliptic.P384(), rnd)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrRandomSource, err)
	}
	serial, err := randomSerial(rnd)
	if err != nil {
		return nil, nil, err
	}
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: AuthorityCommonName},
		NotBefore:             now.Add(-clockSkew),
		NotAfter:              now.Add(authorityValidity),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		SignatureAlgorithm:    x509.ECDSAWithSHA384,
	}
	der, err := x509.CreateCertificate(rnd, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrSigning, err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrAuthorityFiles, err)
	}
	if err := writePair(certPath, keyPath, der, key); err != nil {
		return nil, nil, err
	}
	return cert, key, nil
}

func namesAll(server *x509.Certificate, hosts []string) bool {
	for _, host := range hosts {
		if server.VerifyHostname(host) != nil {
			return false
		}
	}
	return true
}

func issueServerCertificate(caCert *x509.Certificate, caKey *ecdsa.PrivateKey, hosts []string, now time.Time, rnd io.Reader, certPath, keyPath string) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	key, err := ecdsa.GenerateKey(elliptic.P384(), rnd)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrRandomSource, err)
	}
	serial, err := randomSerial(rnd)
	if err != nil {
		return nil, nil, err
	}
	dnsNames, ips := serverNames(hosts)
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: DaemonCommonName},
		NotBefore:             now.Add(-clockSkew),
		NotAfter:              now.Add(serverCertValidity),
		DNSNames:              dnsNames,
		IPAddresses:           ips,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  false,
	}
	der, err := x509.CreateCertificate(rnd, template, caCert, &key.PublicKey, caKey)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrSigning, err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrAuthorityFiles, err)
	}
	if err := writePair(certPath, keyPath, der, key); err != nil {
		return nil, nil, err
	}
	return cert, key, nil
}

func serverNames(hosts []string) ([]string, []net.IP) {
	dnsNames := []string{"localhost"}
	ips := []net.IP{net.ParseIP("127.0.0.1"), net.IPv6loopback}
	for _, host := range hosts {
		if ip := net.ParseIP(host); ip != nil {
			ips = append(ips, ip)
			continue
		}
		dnsNames = append(dnsNames, host)
	}
	return dnsNames, ips
}

func writePair(certPath, keyPath string, der []byte, key *ecdsa.PrivateKey) error {
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrAuthorityFiles, err)
	}
	if err := writePrivate(keyPath, pem.EncodeToMemory(&pem.Block{Type: pemECKey, Bytes: keyDER})); err != nil {
		return err
	}
	return writePrivate(certPath, pem.EncodeToMemory(&pem.Block{Type: pemCertificate, Bytes: der}))
}

func writePrivate(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+temporarySuffix+"*")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrAuthorityFiles, err)
	}
	temporary := file.Name()
	if err := writeSynced(file, data); err != nil {
		return fmt.Errorf("%w: %w", ErrAuthorityFiles, errors.Join(err, removeTemporary(temporary)))
	}
	if err := os.Rename(temporary, path); err != nil {
		return fmt.Errorf("%w: %w", ErrAuthorityFiles, errors.Join(err, removeTemporary(temporary)))
	}
	if err := syncDirectory(filepath.Dir(path)); err != nil {
		return fmt.Errorf("%w: %w", ErrAuthorityFiles, err)
	}
	return nil
}

func writeSynced(file *os.File, data []byte) error {
	if _, err := file.Write(data); err != nil {
		return errors.Join(err, file.Close())
	}
	if err := file.Sync(); err != nil {
		return errors.Join(err, file.Close())
	}
	return file.Close()
}

func removeTemporary(name string) error {
	if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func parseCertificatePEM(data []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(data)
	if block == nil || block.Type != pemCertificate {
		return nil, ErrAuthorityFiles
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAuthorityFiles, err)
	}
	return cert, nil
}

func parseKeyPEM(data []byte) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(data)
	if block == nil || block.Type != pemECKey {
		return nil, ErrAuthorityFiles
	}
	key, err := x509.ParseECPrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAuthorityFiles, err)
	}
	return key, nil
}

func randomSerial(rnd io.Reader) (*big.Int, error) {
	raw := make([]byte, serialBytes)
	if _, err := io.ReadFull(rnd, raw); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRandomSource, err)
	}
	raw[0] &= serialTopBitMask
	serial := new(big.Int).SetBytes(raw)
	if serial.Sign() == 0 {
		serial.SetInt64(1)
	}
	return serial, nil
}
