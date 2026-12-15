package devices

import (
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"testing"
	"time"
)

func TestANewAuthorityIsSignedWithP384AndSHA384(t *testing.T) {
	cert, key, err := loadOrCreateAuthorityCertificate(openTestRoot(t, t.TempDir()), time.Now(), rand.Reader, false)
	if err != nil {
		t.Fatal(err)
	}
	if key.Curve != elliptic.P384() {
		t.Fatalf("authority curve %s, want P-384", key.Curve.Params().Name)
	}
	if cert.SignatureAlgorithm != x509.ECDSAWithSHA384 {
		t.Fatalf("authority signed with %v, want ECDSA with SHA-384", cert.SignatureAlgorithm)
	}
}
