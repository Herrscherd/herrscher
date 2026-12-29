// Package connectors is the host of the connector plugins: the catalogue of
// the instances a daemon exposes to its agents, the access each agent holds on
// each, the secrets their sign in yielded, the local files a call reads or
// writes, and the journal of what each session read and wrote, with its
// quotas. It knows no connector: every family, kind and operation comes from
// the declarations of a [connector.Connector].
//
// [connector.Connector]: https://pkg.go.dev/github.com/Herrscherd/herrscher-contracts/connector#Connector
package connectors

import (
	"fmt"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// Access is what an agent may do on an instance.
type Access int

const (
	// AccessNone hides the instance from the agent.
	AccessNone Access = iota
	// AccessRead lets the agent list and read inside the exposed folders.
	AccessRead
	// AccessWrite also lets the agent ask to write a file, each write put to the operator.
	AccessWrite
	// AccessSend also lets the agent send what it wrote, granted by the operator alone.
	AccessSend
)

const (
	accessNoneName  = "none"
	accessReadName  = "read"
	accessWriteName = "write"
	accessSendName  = "send"
)

// UnknownAccessError reports an access level that names none of the access levels.
type UnknownAccessError struct {
	Value string
}

func (e *UnknownAccessError) Error() string {
	return fmt.Sprintf("access %q is none of %s", e.Value, clitext.Enumeration(AccessNames()).Text(i18n.English))
}

// AccessNames lists the access levels an operator writes, in the order of their values.
func AccessNames() []string {
	levels := []Access{AccessNone, AccessRead, AccessWrite, AccessSend}
	names := make([]string, 0, len(levels))
	for _, level := range levels {
		names = append(names, level.String())
	}
	return names
}

// ParseAccess reads an access level as an operator writes it.
func ParseAccess(raw string) (Access, error) {
	switch raw {
	case accessNoneName:
		return AccessNone, nil
	case accessReadName:
		return AccessRead, nil
	case accessWriteName:
		return AccessWrite, nil
	case accessSendName:
		return AccessSend, nil
	}
	return AccessNone, &UnknownAccessError{Value: raw}
}

func (a Access) String() string {
	switch a {
	case AccessNone:
		return accessNoneName
	case AccessRead:
		return accessReadName
	case AccessWrite:
		return accessWriteName
	case AccessSend:
		return accessSendName
	}
	return fmt.Sprintf("access(%d)", int(a))
}

// Allows reports whether holding a covers the need.
func (a Access) Allows(need Access) bool {
	return a >= need
}

// MarshalText writes the access as its name.
func (a Access) MarshalText() ([]byte, error) {
	return []byte(a.String()), nil
}

// UnmarshalText reads the access from its name.
func (a *Access) UnmarshalText(text []byte) error {
	parsed, err := ParseAccess(string(text))
	if err != nil {
		return err
	}
	*a = parsed
	return nil
}
