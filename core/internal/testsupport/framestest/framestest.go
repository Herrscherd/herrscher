// Package framestest renders the frames of the event stream as text, so a test can compare them and print them.
package framestest

import (
	"strings"

	"github.com/Herrscherd/herrscher-contracts/protocol"
)

// Texts gives each frame as its type, a colon, then its text and its value.
func Texts(frames []protocol.EventFrame) []string {
	texts := make([]string, len(frames))
	for idx := range frames {
		texts[idx] = frames[idx].T + ":" + frames[idx].Text + frames[idx].Value
	}
	return texts
}

// Same reports whether the texts of frames are exactly want.
func Same(frames []protocol.EventFrame, want ...string) bool {
	return strings.Join(Texts(frames), "|") == strings.Join(want, "|")
}
