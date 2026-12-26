package manager

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const handoffSummaryTail = 12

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

func buildHandoffSeed(entries []transcripts.Entry, mode HandoffMode) string {
	if len(entries) == 0 {
		return ""
	}
	elided := 0
	if mode == HandoffSummary && len(entries) > handoffSummaryTail {
		elided = len(entries) - handoffSummaryTail
		entries = entries[elided:]
	}
	var text strings.Builder
	text.WriteString("[Conversation resumed after a model change. Context of the earlier thread below; continue it.]\n")
	if elided > 0 {
		fmt.Fprintf(&text, "(%d earlier turns elided)\n", elided)
	}
	for idx := range entries {
		if entries[idx].Text == "" {
			continue
		}
		fmt.Fprintf(&text, "%s: %s\n", entries[idx].Role, entries[idx].Text)
	}
	return text.String()
}
