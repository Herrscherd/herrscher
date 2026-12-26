package agent

import (
	"crypto/sha256"
	"encoding/hex"
)

// SoulFingerprint returns the fingerprint of a persona text, which is what a session keeps to know the soul it was given.
func SoulFingerprint(soul string) string {
	sum := sha256.Sum256([]byte(soul))
	return hex.EncodeToString(sum[:])
}

// SoulFingerprint returns the fingerprint of the persona this agent holds on disk now.
func (a Agent) SoulFingerprint() (string, error) {
	soul, err := readSoul(a.Home)
	if err != nil {
		return "", err
	}
	return SoulFingerprint(soul), nil
}

// SoulSession is a session kept on a soul that is no longer the one its agent holds: its name, and the title it shows.
type SoulSession struct {
	Name  string `json:"name"`
	Title string `json:"title"`
}
