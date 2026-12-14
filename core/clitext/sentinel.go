package clitext

import "github.com/Herrscherd/herrscher-contracts/i18n"

// MessageError is a failure whose message is a key of the catalogue. Its Error text is the English rendering of that key; the command line renders Key in the language of the caller.
type MessageError struct {
	key   Key
	alias error
}

// NewMessageError declares a failure with the key of its message.
func NewMessageError(key Key) *MessageError {
	return &MessageError{key: key}
}

// NewMessageErrorFor declares a failure owned by this module that also matches alias through errors.Is,
// for a failure that another module declares and returns.
func NewMessageErrorFor(key Key, alias error) *MessageError {
	return &MessageError{key: key, alias: alias}
}

// Is reports whether target is the alias of the failure.
func (e *MessageError) Is(target error) bool {
	return e.alias != nil && target == e.alias
}

// Alias returns the error of another module that the failure stands for, or nil.
func (e *MessageError) Alias() error {
	return e.alias
}

// Error returns the English rendering of the message of the failure.
func (e *MessageError) Error() string {
	text, err := hostMessages().Text(i18n.English, e.key, nil)
	if err != nil {
		return string(e.key)
	}
	return text
}

// Key returns the catalogue key of the message of the failure.
func (e *MessageError) Key() Key {
	return e.key
}

// MessageErrorsIn returns every MessageError of the error tree of err, in the order the tree reads.
func MessageErrorsIn(err error) []*MessageError {
	if err == nil {
		return nil
	}
	if leaf, isLeaf := err.(messageLeaf); isLeaf {
		return []*MessageError{leaf.messageError()}
	}
	var found []*MessageError
	for _, branch := range unwrapBranches(err) {
		found = append(found, MessageErrorsIn(branch)...)
	}
	return found
}

type messageLeaf interface {
	messageError() *MessageError
}

func (e *MessageError) messageError() *MessageError {
	return e
}

func unwrapBranches(err error) []error {
	if many, isMany := err.(interface{ Unwrap() []error }); isMany {
		return many.Unwrap()
	}
	if one, isOne := err.(interface{ Unwrap() error }); isOne {
		return []error{one.Unwrap()}
	}
	return nil
}
