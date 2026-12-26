package accounts

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accountlist"
)

// ErrLabel reports a display name that is too long or holds a character that cannot be shown as typed.
var ErrLabel = errors.New("account label is not valid")

// ParseLabel returns the display name to store: trimmed, empty to clear it, and valid as accountlist.ValidLabel says.
func ParseLabel(text string) (string, error) {
	label := strings.TrimSpace(text)
	if !accountlist.ValidLabel(label) {
		return "", ErrLabel
	}
	return label, nil
}

// SetLabel names a stored profile for display, or clears the name when label is empty.
func (s Store) SetLabel(ctx context.Context, vendor string, name contracts.ProfileName, label string) error {
	dir, err := s.Dir(vendor, name)
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(dir); statErr != nil {
		return fmt.Errorf("%s/%s: %w", vendor, name, ErrNotFound)
	}
	clean, err := ParseLabel(label)
	if err != nil {
		return err
	}
	return s.updateLabels(ctx, func(labels map[string]string) {
		if clean == "" {
			delete(labels, labelKey(vendor, string(name)))
			return
		}
		labels[labelKey(vendor, string(name))] = clean
	})
}
