package bots

import "fmt"

const (
	unknownIgnoreWord = "ignore"
	unknownReadWord   = "read"
)

// Unknown says what a bot does with a message from someone linked to no person: ignore it, or answer it in a session that only reads.
type Unknown int

// Unknown kinds, where UnknownIgnore is the zero value and the default.
const (
	UnknownIgnore Unknown = iota
	UnknownRead
)

// UnknownNames lists the words an unknown-people setting accepts, in the order an operator reads them.
func UnknownNames() []string { return []string{unknownIgnoreWord, unknownReadWord} }

// ParseUnknown reads ignore or read, and refuses any other word with the list of the words it accepts.
func ParseUnknown(field, text string) (Unknown, error) {
	if text == unknownIgnoreWord {
		return UnknownIgnore, nil
	}
	if text == unknownReadWord {
		return UnknownRead, nil
	}
	return UnknownIgnore, &ValueError{Field: field, Value: text, Admitted: UnknownNames()}
}

// String returns the word of the kind.
func (u Unknown) String() string {
	if u == UnknownRead {
		return unknownReadWord
	}
	return unknownIgnoreWord
}

// MarshalText writes the word of the kind, as a rule file holds it.
func (u Unknown) MarshalText() ([]byte, error) {
	return []byte(u.String()), nil
}

// UnmarshalText reads the word of a rule file, and refuses a word that is not one of UnknownNames.
func (u *Unknown) UnmarshalText(text []byte) error {
	parsed, err := ParseUnknown("unknown", string(text))
	if err != nil {
		return fmt.Errorf("bot rule unknown people: %w", err)
	}
	*u = parsed
	return nil
}

// Reads reports whether the kind lets an unknown person have a read-only session answer.
func (u Unknown) Reads() bool { return u == UnknownRead }
