package forgecmd

import (
	"strings"

	"github.com/Herrscherd/herrscher/core/termpaint"
)

func remoteBody(text string) string {
	return termpaint.EscapeLines(strings.ReplaceAll(text, "\r\n", "\n")).String()
}
