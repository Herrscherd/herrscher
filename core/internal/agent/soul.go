package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// SoulFingerprint returns the fingerprint of a persona text, which is what a session keeps to know the soul it was given.
func SoulFingerprint(soul string) string {
	sum := sha256.Sum256([]byte(soul))
	return hex.EncodeToString(sum[:])
}

// SoulFingerprint returns the fingerprint of the persona this agent holds on disk now.
func (a Agent) SoulFingerprint() (string, error) {
	buf, err := os.ReadFile(filepath.Join(a.Home, soulFile))
	if errors.Is(err, fs.ErrNotExist) {
		return SoulFingerprint(""), nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", soulFile, err)
	}
	return SoulFingerprint(string(buf)), nil
}

// SoulSession is a session kept on a soul that is no longer the one its agent holds: its name, and the title it shows.
type SoulSession struct {
	Name  string `json:"name"`
	Title string `json:"title"`
}
