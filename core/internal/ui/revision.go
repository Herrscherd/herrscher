package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// Content is a stored document, byte for byte; nil is a document that does not exist.
type Content []byte

// Revision names the content, so a writer can tell whether it changed since it was read. An absent document has one too.
func (c Content) Revision() string {
	sum := sha256.Sum256(c)
	return hex.EncodeToString(sum[:])
}

// Readable reports whether the content is a JSON value, the only thing the app can read back.
func (c Content) Readable() bool { return json.Valid(c) }

// Expected is the revision a writer read before changing a document; the zero value expects nothing.
type Expected struct {
	Revision string
	Given    bool
}

func (e Expected) refuses(current Content) bool { return e.Given && current.Revision() != e.Revision }
