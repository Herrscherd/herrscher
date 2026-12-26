// Package accountlist is the list of the vendor accounts of one machine, in the form that machine prints it and that another reads it.
package accountlist

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
)

// State is what the vendor CLI says of the login of an account.
type State string

// The states of an account. Unknown is an account whose vendor CLI gave no answer that can be read.
const (
	Connected    State = "connected"
	Disconnected State = "disconnected"
	Unknown      State = "unknown"
)

// Text names the state in the language of text.
func (s State) Text(text *clitext.Translator) string {
	switch s {
	case Connected:
		return text.Text(clitext.AccountStateConnected, nil)
	case Disconnected:
		return text.Text(clitext.AccountStateDisconnected, nil)
	case Unknown:
	}
	return text.Text(clitext.AccountStateUnknown, nil)
}

// Account is one account of a machine. Name is contracts.NativeProfile for the login the vendor CLI keeps outside the profiles.
type Account struct {
	Vendor  string `json:"vendor"`
	Name    string `json:"name"`
	Default bool   `json:"default,omitempty"`
	State   State  `json:"state"`
	Login   string `json:"login,omitempty"`
	Label   string `json:"label,omitempty"`

	Facts
}

const maxLoginLength = 254

// MaxLabelLength bounds the display name of an account, in runes.
const MaxLabelLength = 64

// ValidLabel reports whether text can be a display name: at most MaxLabelLength runes, with no control character and no invisible or direction-changing format character, so that a name cannot pass for another.
func ValidLabel(text string) bool {
	return utf8.RuneCountInString(text) <= MaxLabelLength && !strings.ContainsFunc(text, unforgeable)
}

func unforgeable(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
}

func (a Account) trustedLogin() bool {
	if a.Login == "" {
		return true
	}
	return a.State == Connected && len(a.Login) <= maxLoginLength && !strings.ContainsFunc(a.Login, unicode.IsControl)
}

func (a Account) valid() bool {
	if !slices.Contains(declaration.ProfileKinds(), a.Vendor) {
		return false
	}
	if !slices.Contains([]State{Connected, Disconnected, Unknown}, a.State) {
		return false
	}
	_, err := contracts.ParseProfileName(a.Name)
	return err == nil || a.Name == contracts.NativeProfile
}

// List is the accounts of one machine.
type List []Account

// MarshalJSON prints a list without any account as an empty array.
func (l List) MarshalJSON() ([]byte, error) {
	return json.Marshal(append([]Account{}, l...))
}

// Parse reads the list another machine printed. That machine is not trusted: an account that cannot exist here is dropped.
func Parse(answer []byte) (List, error) {
	var listed List
	if err := json.Unmarshal(answer, &listed); err != nil {
		return nil, fmt.Errorf("read the listed accounts: %w", err)
	}
	listed = slices.DeleteFunc(listed, func(account Account) bool { return !account.valid() })
	for idx := range listed {
		if !listed[idx].trustedLogin() {
			listed[idx].Login = ""
		}
		if !ValidLabel(listed[idx].Label) {
			listed[idx].Label = ""
		}
		listed[idx].Facts = listed[idx].Facts.trusted()
	}
	return listed, nil
}

// RenderText prints one line per account.
func (l List) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	text := messages.For(lang)
	lines := l.Lines(text)
	return strings.Join(lines, "\n"), text.Err()
}

// Lines returns the line of each account.
func (l List) Lines(text *clitext.Translator) []string {
	lines := make([]string, 0, len(l))
	for _, account := range l {
		lines = append(lines, account.line(text))
	}
	return lines
}

func (a Account) line(text *clitext.Translator) string {
	name, marker := a.Name, ""
	if name == contracts.NativeProfile {
		name = text.Text(clitext.AccountNativeLabel, nil)
	}
	if a.Default {
		marker = " " + text.Text(clitext.DefaultMarker, nil)
	}
	return fmt.Sprintf("%-8s %-10s %s%s%s%s", a.Vendor, name, a.State.Text(text), a.loginMark(), a.labelMark(), marker)
}

func (a Account) labelMark() string {
	if a.Label == "" {
		return ""
	}
	return " (" + a.Label + ")"
}

func (a Account) loginMark() string {
	if a.Login == "" {
		return ""
	}
	return " [" + a.Login + "]"
}

// Label names the account a session asked for: a profile, the native login, or the default of the vendor when it asked for none.
func Label(translator *clitext.Translator, chosen string) string {
	switch chosen {
	case "":
		return translator.Text(clitext.SessionAccountVendorDefault, nil)
	case contracts.NativeProfile:
		return translator.Text(clitext.SessionAccountNative, nil)
	}
	return chosen
}
