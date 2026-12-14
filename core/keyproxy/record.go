package keyproxy

import (
	"time"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const maxCallField = 1 << 10

// Outcome is how one relayed call ended.
type Outcome string

const (
	// OutcomeDone is a call the upstream answered below 500.
	OutcomeDone Outcome = "done"
	// OutcomeFailed is a call the upstream could not answer or answered with a server error.
	OutcomeFailed Outcome = "failed"
	// OutcomeRefusedLevel is a call past the level its token holds.
	OutcomeRefusedLevel Outcome = "refused-level"
	// OutcomeExpired is a call presenting a token that ran out of its time to live.
	OutcomeExpired Outcome = "expired"
	// OutcomeRevoked is a call presenting a token that was revoked.
	OutcomeRevoked Outcome = "revoked"
)

// Call is one relayed call as the journal of its connection keeps it. It never carries the token
// nor any header or body. Level is the level the call required, and Status the answer it received.
type Call struct {
	Time       time.Time       `json:"time"`
	Connection string          `json:"connection"`
	Person     string          `json:"person,omitempty"`
	Session    string          `json:"session,omitempty"`
	Method     string          `json:"method"`
	Path       string          `json:"path"`
	Level      contracts.Level `json:"level"`
	Outcome    Outcome         `json:"outcome"`
	Status     int             `json:"status"`
	FieldsCut  bool            `json:"fieldsCut"`
}

// Recorder keeps the calls the proxy relays or refuses, one at a time.
type Recorder interface {
	Record(Call)
}

func (p *Proxy) record(call Call) {
	if p.recorder != nil {
		p.recorder.Record(call)
	}
}

func (c *Call) bound() {
	method, methodCut := cutField(c.Method)
	path, pathCut := cutField(c.Path)
	c.Method, c.Path, c.FieldsCut = method, path, methodCut || pathCut
}

func cutField(value string) (string, bool) {
	if len(value) <= maxCallField {
		return value, false
	}
	cut := maxCallField
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	return value[:cut], true
}
