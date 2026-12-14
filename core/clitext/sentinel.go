package clitext

import "github.com/Herrscherd/herrscher-contracts/i18n"

// MessageError is a failure whose message is a key of the catalogue, with the params that key declares. Its Error text is the English rendering of that message; the command line renders Key and Params in the language of the caller.
type MessageError struct {
	key    Key
	params Params
	alias  error
}

// KeyError is a sentinel that errors.Is matches against every failure carrying its key, whatever its params. It is never returned as a failure.
type KeyError struct {
	key Key
}

// MatchKey returns the sentinel that matches every failure of key through errors.Is.
func MatchKey(key Key) KeyError {
	return KeyError{key: key}
}

// Error returns the key of the sentinel, which is only a target for errors.Is.
func (m KeyError) Error() string {
	return string(m.key)
}

// NewMessageError declares a failure with the key of a message that takes no parameter.
func NewMessageError(key Key) *MessageError {
	return &MessageError{key: key}
}

// NewMessageErrorFor declares a failure owned by this module that also matches alias through errors.Is,
// for a failure that another module declares and returns.
func NewMessageErrorFor(key Key, alias error) *MessageError {
	return &MessageError{key: key, alias: alias}
}

func newParamError(key Key, params Params) *MessageError {
	return &MessageError{key: key, params: params}
}

func newParamErrorFor(key Key, params Params, alias error) *MessageError {
	return &MessageError{key: key, params: params, alias: alias}
}

// Is reports whether target is the alias of the failure, or the KeyError of its key.
func (e *MessageError) Is(target error) bool {
	if match, isKey := target.(KeyError); isKey {
		return match.key == e.key
	}
	return e.alias != nil && target == e.alias
}

// Alias returns the error of another module that the failure stands for, or nil.
func (e *MessageError) Alias() error {
	return e.alias
}

// Error returns the English rendering of the message of the failure.
func (e *MessageError) Error() string {
	text, err := hostMessages().Text(i18n.English, e.key, e.params)
	if err != nil {
		return string(e.key)
	}
	return text
}

// Key returns the catalogue key of the message of the failure.
func (e *MessageError) Key() Key {
	return e.key
}

// Params returns the params that fill the message of the failure, or nil when the key takes none.
func (e *MessageError) Params() Params {
	return e.params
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
