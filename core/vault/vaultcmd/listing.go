package vaultcmd

import (
	"errors"
	"time"

	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	placeKeyring        = "keyring"
	placeFile           = "file"
	fallbackTimeout     = "timeout"
	fallbackUnreadable  = "unreadable"
	fallbackUnavailable = "unavailable"
)

type vaultListing struct {
	Key     vaultKey     `json:"key"`
	Entries []vaultEntry `json:"entries"`
}

type vaultKey struct {
	Place    string `json:"place"`
	Account  string `json:"account,omitempty"`
	Path     string `json:"path,omitempty"`
	Fallback string `json:"fallback,omitempty"`
}

type vaultEntry struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	UpdatedAt string `json:"updatedAt"`
}

func newListing(home vault.KeyHome, infos []vault.Info) vaultListing {
	entries := make([]vaultEntry, 0, len(infos))
	for _, info := range infos {
		entries = append(entries, vaultEntry{Name: info.Name, Type: info.Type, UpdatedAt: info.UpdatedAt.UTC().Format(time.RFC3339)})
	}
	return vaultListing{Key: keyOf(home), Entries: entries}
}

func keyOf(home vault.KeyHome) vaultKey {
	key := vaultKey{Place: placeFile, Path: home.Path}
	if home.Keyring {
		key = vaultKey{Place: placeKeyring, Account: home.Account}
	}
	if home.Fallback != nil {
		key.Fallback = fallbackCode(home.Fallback)
	}
	return key
}

func fallbackCode(reason error) string {
	switch {
	case errors.Is(reason, vault.ErrKeyringTimeout):
		return fallbackTimeout
	case errors.Is(reason, vault.ErrKeyEncoding), errors.Is(reason, vault.ErrKeyLength):
		return fallbackUnreadable
	default:
		return fallbackUnavailable
	}
}
