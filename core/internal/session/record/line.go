package record

import (
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/timeline"
)

// Speaker tells who a line of the transcript comes from.
type Speaker string

// The speakers of a transcript.
const (
	Person Speaker = "user"
	Agent  Speaker = "assistant"
	Host   Speaker = "notice"
)

// Tokens is what a turn read and wrote. Context is the size of the last prompt the agent sent.
type Tokens struct {
	In          int
	Out         int
	CacheRead   int
	CacheCreate int
	Context     int
}

// Line is one line of the transcript of a session. Displayed is what the conversations saw, empty when it is Text.
type Line struct {
	At          time.Time
	Speaker     Speaker
	Origin      string
	Exchange    exchange.Exchange
	TurnID      string
	Text        string
	Displayed   string
	Interrupted bool
	Cost        float64
	Tokens      Tokens
	Took        time.Duration
	Calls       []timeline.Call
	Injected    []contracts.InjectedPart
}

// Interruption is the line that says a turn was cut before its end.
func Interruption(turnID string, at time.Time) Line {
	return Line{At: at, Speaker: Host, Interrupted: true, TurnID: turnID}
}

func (l Line) says() bool {
	return l.Text != "" || l.Displayed != "" || len(l.Calls) > 0
}
