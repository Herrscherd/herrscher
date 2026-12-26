package lifecycle

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const (
	handoffSummaryTail = 12
	// HandoffDepth is how many turns of a transcript a handoff reads at most.
	HandoffDepth  = 200
	seedAttempts  = 20
	seedRetryWait = 150 * time.Millisecond
)

// HandoffMode is how much of the earlier conversation a session switch carries into the new backend.
type HandoffMode string

// The handoff modes a session switch accepts: none carries nothing, full the whole recorded conversation, summary its last turns.
const (
	HandoffNone    HandoffMode = "none"
	HandoffFull    HandoffMode = "full"
	HandoffSummary HandoffMode = "summary"
)

// HandoffModes lists every handoff mode.
func HandoffModes() []HandoffMode {
	return []HandoffMode{HandoffNone, HandoffFull, HandoffSummary}
}

// HandoffModeNames lists the words that name a handoff mode, in the order of HandoffModes.
func HandoffModeNames() []string {
	modes := HandoffModes()
	names := make([]string, 0, len(modes))
	for _, mode := range modes {
		names = append(names, string(mode))
	}
	return names
}

// ParseHandoffMode reads a handoff mode word and reports false for any other.
func ParseHandoffMode(word string) (HandoffMode, bool) {
	mode := HandoffMode(word)
	return mode, slices.Contains(HandoffModes(), mode)
}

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
func (c Courier) Carry(ctx context.Context, session string, turns []transcripts.Entry, mode HandoffMode) bool {
	message := handoffText(turns, mode)
	return message == "" || c.Deliver(ctx, session, message)
}

func handoffText(turns []transcripts.Entry, mode HandoffMode) string {
	if len(turns) == 0 {
		return ""
	}
	elided := 0
	if mode == HandoffSummary && len(turns) > handoffSummaryTail {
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
