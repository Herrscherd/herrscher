package lifecycle

import (
	"context"
	"fmt"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const (
	handoffSummaryTail = 12
	// HandoffDepth is how many turns of a transcript a handoff reads at most.
	HandoffDepth  = 200
	seedAttempts  = 20
	seedRetryWait = 150 * time.Millisecond
)

// Courier hands a message to a live session, and tries again while the session is not ready to take it. Refuse is told once when the courier gives up.
type Courier struct {
	Seed   func(session, message string) bool
	Refuse func(session, message string)
	After  func(wait time.Duration) <-chan time.Time
}

// Deliver hands message to session, and reports whether the session took it.
func (c Courier) Deliver(ctx context.Context, session, message string) bool {
	for range seedAttempts {
		if c.Seed(session, message) {
			return true
		}
		select {
		case <-ctx.Done():
			c.Refuse(session, message)
			return false
		case <-c.After(seedRetryWait):
		}
	}
	c.Refuse(session, message)
	return false
}

// Carry hands the earlier turns to session as mode asks, so a backend that keeps no transcript of its own carries the conversation on. It reports true when there is nothing to carry.
func (c Courier) Carry(ctx context.Context, session string, turns []transcripts.Entry, mode contracts.HandoffMode) bool {
	message := handoffText(turns, mode)
	return message == "" || c.Deliver(ctx, session, message)
}

func handoffText(turns []transcripts.Entry, mode contracts.HandoffMode) string {
	if len(turns) == 0 {
		return ""
	}
	elided := 0
	if mode == contracts.HandoffSummary && len(turns) > handoffSummaryTail {
		elided = len(turns) - handoffSummaryTail
		turns = turns[elided:]
	}
	var text strings.Builder
	text.WriteString("[Conversation resumed after a model change. Context of the earlier thread below; continue it.]\n")
	if elided > 0 {
		fmt.Fprintf(&text, "(%d earlier turns elided)\n", elided)
	}
	for idx := range turns {
		if turns[idx].Text == "" {
			continue
		}
		fmt.Fprintf(&text, "%s: %s\n", turns[idx].Role, turns[idx].Text)
	}
	return text.String()
}
