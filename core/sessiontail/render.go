package sessiontail

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	clockLayout  = time.TimeOnly
	unknownClock = "--:--:--"
	clockWidth   = len(unknownClock)
	labelWidth   = 11
	columnGap    = "  "
)

const columnWidth = clockWidth + len(columnGap) + labelWidth + len(columnGap)

// Render writes line as one readable row in lang: its clock, its label, then its
// text, with a multi-line text carried under the text column. pal colors the
// columns; the zero palette writes plain text.
func Render(writer io.Writer, line Line, lang i18n.Language, pal termpaint.Palette) error {
	label, err := labelOf(line.Kind, lang)
	if err != nil {
		return err
	}
	prefix := termpaint.Paint(pal.Dim, clockOf(line.Ts)) +
		columnGap +
		termpaint.Paint(styleOf(line.Kind, pal), termpaint.PadRight(label, labelWidth)) +
		columnGap
	_, err = fmt.Fprintln(writer, strings.TrimRight(prefix+indented(line.Text), " "))
	return err
}

func labelOf(kind Kind, lang i18n.Language) (string, error) {
	key, ok := labelKeyOf(kind)
	if !ok {
		return string(kind), nil
	}
	return clitext.Text(lang, key, nil)
}

func labelKeyOf(kind Kind) (clitext.Key, bool) {
	switch kind {
	case KindHuman:
		return clitext.SessionTailKindHuman, true
	case KindText:
		return clitext.SessionTailKindText, true
	case KindStatus:
		return clitext.SessionTailKindStatus, true
	case KindPaused:
		return clitext.SessionTailKindPaused, true
	case KindAbandoned:
		return clitext.SessionTailKindAbandoned, true
	case KindDone:
		return clitext.SessionTailKindDone, true
	}
	return "", false
}

func clockOf(ts string) string {
	when, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return unknownClock
	}
	return when.Local().Format(clockLayout)
}

func indented(text string) string {
	trimmed := strings.TrimRight(text, "\n")
	return strings.ReplaceAll(trimmed, "\n", "\n"+strings.Repeat(" ", columnWidth))
}

func styleOf(kind Kind, pal termpaint.Palette) termpaint.Style {
	switch kind {
	case KindHuman:
		return pal.Accent
	case KindStatus:
		return pal.Dim
	case KindPaused:
		return pal.Warn
	case KindAbandoned:
		return pal.Bad
	case KindDone:
		return pal.Good
	case KindText:
	}
	return nil
}
