package keyproxy

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

var (
	// ErrLeaseConnection reports a grant asked for a lease that names no connection.
	ErrLeaseConnection = errors.New("lease names no connection")
	// ErrLeaseTTL reports a grant asked for a lease without a positive time to live.
	ErrLeaseTTL = errors.New("lease has no positive time to live")
	// ErrLeaseLevel reports a grant asked for a lease whose level is none of the four levels.
	ErrLeaseLevel = errors.New("lease names an unknown level")
)

// Lease is what a grant binds: the connection it relays to, the session and the person it serves,
// the level it reaches, and how long its token lives without a call.
type Lease struct {
	Connection string
	Session    string
	Person     string
	Level      contracts.Level
	TTL        time.Duration
}

func (l Lease) validate() error {
	if strings.TrimSpace(l.Connection) == "" {
		return ErrLeaseConnection
	}
	if l.TTL <= 0 {
		return ErrLeaseTTL
	}
	if _, known := levelRank(l.Level); !known {
		return fmt.Errorf("%q: %w", l.Level, ErrLeaseLevel)
	}
	return nil
}

const (
	rankRead = iota
	rankWrite
	rankSend
	rankAdmin
)

func levelRank(level contracts.Level) (int, bool) {
	switch level {
	case contracts.LevelRead:
		return rankRead, true
	case contracts.LevelWrite:
		return rankWrite, true
	case contracts.LevelSend:
		return rankSend, true
	case contracts.LevelAdmin:
		return rankAdmin, true
	}
	return 0, false
}

func levelReaches(held, required contracts.Level) bool {
	heldRank, heldKnown := levelRank(held)
	requiredRank, requiredKnown := levelRank(required)
	return heldKnown && requiredKnown && heldRank >= requiredRank
}

func defaultLevel(request *http.Request) contracts.Level {
	switch request.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return contracts.LevelRead
	}
	return contracts.LevelWrite
}
