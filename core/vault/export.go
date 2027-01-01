package vault

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"filippo.io/age"
	"filippo.io/age/armor"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ExportVersion is the format version of the decrypted export, a JSON object with a version and the list of entries.
const ExportVersion = 1

const (
	pqRecipientPrefix = "age1pq1"
	exportClosing     = "]}"
	exportSeparator   = ","
)

var (
	// ErrNotPostQuantum reports a recipient that is not a post-quantum hybrid key, such as a classic X25519 or SSH key, so the export would not resist a quantum attacker.
	ErrNotPostQuantum = localized.NewSentinel(clitext.HostFaultVaultNotPostQuantum, "export recipient must be a post-quantum key starting with age1pq1: create one with age-keygen -pq")
	// ErrBadRecipient reports a post-quantum recipient whose encoding does not parse.
	ErrBadRecipient = localized.NewSentinel(clitext.HostFaultVaultBadRecipient, "export recipient is not a valid post-quantum age key")
	// ErrExportWrite reports an export that could not be encrypted or written to its destination.
	ErrExportWrite = localized.NewSentinel(clitext.HostFaultVaultExportWrite, "vault export could not be written")
	// ErrExportExists reports an export file that already exists, which the export never overwrites.
	ErrExportExists = localized.NewSentinel(clitext.HostFaultVaultExportExists, "export file already exists, choose another name")
	// ErrExportTooLarge reports an export whose armored text is past the bound a daemon reply carries, so nothing is sent.
	ErrExportTooLarge = localized.NewSentinel(clitext.HostFaultVaultExportTooLarge, "vault export is too large for one reply")
)

type exportEntry struct {
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	UpdatedAt time.Time `json:"updated_at"`
	Value     string    `json:"value"`
}

// Export writes every entry, values included, to dst as an ASCII-armored age file encrypted to the post-quantum recipient. The clear text streams entry by entry and is never assembled in one buffer, and the vault key is never written.
func (v *Vault) Export(dst io.Writer, recipient age.Recipient) error {
	armored := armor.NewWriter(dst)
	encrypted, err := age.Encrypt(armored, recipient)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrExportWrite, err)
	}
	if err := v.writeExport(encrypted); err != nil {
		return err
	}
	if err := encrypted.Close(); err != nil {
		return fmt.Errorf("%w: %w", ErrExportWrite, err)
	}
	if err := armored.Close(); err != nil {
		return fmt.Errorf("%w: %w", ErrExportWrite, err)
	}
	return nil
}

// ParseExportRecipient reads a post-quantum recipient in lower case or all upper case and refuses any other key: a classic or SSH key with ErrNotPostQuantum, a malformed or mixed-case one with ErrBadRecipient.
func ParseExportRecipient(text string) (age.Recipient, error) {
	trimmed := strings.TrimSpace(text)
	lowered := strings.ToLower(trimmed)
	if !strings.HasPrefix(lowered, pqRecipientPrefix) {
		return nil, ErrNotPostQuantum
	}
	if trimmed != lowered && trimmed != strings.ToUpper(trimmed) {
		return nil, ErrBadRecipient
	}
	recipient, err := age.ParseHybridRecipient(lowered)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadRecipient, err)
	}
	return recipient, nil
}

func (v *Vault) writeExport(dst io.Writer) error {
	if _, err := fmt.Fprintf(dst, `{"version":%d,"entries":[`, ExportVersion); err != nil {
		return fmt.Errorf("%w: %w", ErrExportWrite, err)
	}
	for index, info := range v.List() {
		value, err := v.Value(info.Name)
		if err != nil {
			return err
		}
		if err := writeExportEntry(dst, index, exportEntry{Name: info.Name, Type: info.Type, UpdatedAt: info.UpdatedAt, Value: value}); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(dst, exportClosing); err != nil {
		return fmt.Errorf("%w: %w", ErrExportWrite, err)
	}
	return nil
}

func writeExportEntry(dst io.Writer, index int, entry exportEntry) error {
	encoded, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("encode export entry: %w", err)
	}
	if index > 0 {
		if _, err := io.WriteString(dst, exportSeparator); err != nil {
			return fmt.Errorf("%w: %w", ErrExportWrite, err)
		}
	}
	if _, err := dst.Write(encoded); err != nil {
		return fmt.Errorf("%w: %w", ErrExportWrite, err)
	}
	return nil
}
