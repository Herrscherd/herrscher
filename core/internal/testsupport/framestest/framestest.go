// Package framestest renders event frames to comparable text for tests.
package framestest

import (
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Texts renders each frame as its body type and detail, for comparison in tests.
func Texts(frames []contracts.EventFrame) []string {
	texts := make([]string, len(frames))
	for idx := range frames {
		texts[idx] = string(frames[idx].Body.Type()) + ":" + detail(frames[idx].Body)
	}
	return texts
}

// Same reports whether frames render to exactly want.
func Same(frames []contracts.EventFrame, want ...string) bool {
	return strings.Join(Texts(frames), "|") == strings.Join(want, "|")
}

func detail(body contracts.EventBody) string {
	switch body := body.(type) {
	case contracts.GapEvent:
		return string(body.Reason)
	case contracts.CaughtUpEvent:
		return string(body.State)
	case contracts.ClosedEvent:
		return body.Text + string(body.Reason)
	case contracts.ChunkEvent:
		return body.Text
	case contracts.ThinkingEvent:
		return body.Text
	case contracts.StatusTextEvent:
		return body.Text
	case contracts.StatusToolEvent:
		return body.Text
	case contracts.ReplyEvent:
		return body.Text
	case contracts.AbandonedEvent:
		return body.Text
	case contracts.HumanEvent:
		return body.Text
	case contracts.InputEvent:
		return body.Text
	}
	return ""
}
