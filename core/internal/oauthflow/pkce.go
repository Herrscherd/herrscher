package oauthflow

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

const (
	verifierBytes = 64
	stateBytes    = 32
	challengeS256 = "S256"
)

type pkce struct {
	verifier string
}

func newPKCE() (pkce, error) {
	verifier, err := randomToken(verifierBytes)
	if err != nil {
		return pkce{}, err
	}
	return pkce{verifier: verifier}, nil
}

func (p pkce) challenge() string {
	sum := sha256.Sum256([]byte(p.verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func randomToken(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
