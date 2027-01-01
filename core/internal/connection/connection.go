// Package connection holds the connections a daemon can use: which ones exist, what a person may do on each, which one a session runs on, and the token a declared connection keeps in the vault.
package connection

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const refSeparator = ":"

var (
	// ErrUnknown reports a connection that no store holds.
	ErrUnknown = localized.NewSentinel(clitext.StateFaultConnectionUnknown, "no such connection")
	// ErrInUse reports a change to a connection a live session uses.
	ErrInUse = localized.NewSentinel(clitext.StateFaultConnectionInUse, "the connection is used by a live session")
	// ErrExists reports an add of a connection identifier that is already listed.
	ErrExists = localized.NewSentinel(clitext.StateFaultConnectionExists, "the connection already exists")
	// ErrNotMember reports a request or an answer that would reach an organisation connection for a person who is not a member of its organisation.
	ErrNotMember = localized.NewSentinel(clitext.HostFaultConnectionNotMember, "herrscher: this connection belongs to an organisation, and only its members can ask for it or use it: join the organisation again to get access")
)

// InUseError reports the session holding a connection that a change would break.
type InUseError struct {
	Connection string
	Session    string
}

// Error names the connection and the session holding it.
func (e *InUseError) Error() string {
	return fmt.Sprintf("%s: connection %q is used by session %q", ErrInUse, e.Connection, e.Session)
}

// Is matches ErrInUse, so callers can test the sentinel without the session.
func (e *InUseError) Is(target error) bool {
	return target == ErrInUse
}

// Mark records the owner, default flag and last use that the daemon keeps about a connection, declared or computed.
type Mark struct {
	ID           string     `json:"id"`
	Type         string     `json:"type"`
	Owner        string     `json:"owner"`
	Declared     bool       `json:"declared,omitempty"`
	Default      bool       `json:"default,omitempty"`
	Subscription bool       `json:"subscription,omitempty"`
	LastUsed     *time.Time `json:"lastUsed,omitempty"`
}

// ID is the identifier of the connection of a type under a name.
func ID(connectionType, name string) string {
	return connectionType + refSeparator + name
}

// TypeOf returns the type a connection identifier holds.
func TypeOf(connID string) string {
	connectionType, _, _ := strings.Cut(connID, refSeparator)
	return connectionType
}

// NameOf returns the name a connection identifier holds, empty when it only gives a type.
func NameOf(connID string) string {
	_, name, _ := strings.Cut(connID, refSeparator)
	return name
}

// Explain turns what a store refused about a connection into the failure an operator reads. Any other error comes back as it is.
func Explain(messages *clitext.Messages, err error, connID string) error {
	if err == nil {
		return nil
	}
	params := map[string]any{clitext.ParamName: connID}
	switch {
	case errors.Is(err, ErrUnknown):
		return messages.CausedFailure(i18n.English, err, clitext.ConnectionUnknown, params)
	case errors.Is(err, ErrExists):
		return messages.CausedFailure(i18n.English, err, clitext.ConnectionExists, params)
	}
	if inUse, ok := errors.AsType[*InUseError](err); ok {
		return messages.CausedFailure(i18n.English, err, clitext.ConnectionInUse, map[string]any{clitext.ParamName: connID, clitext.ParamSession: inUse.Session})
	}
	return err
}
