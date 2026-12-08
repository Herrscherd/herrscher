package tui

import (
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

// Option adjusts a window before it is drawn. Options exist so a caller can say
// what the window opens on without the TUI growing a constructor per launch path.
type Option func(*model)

// NoticeRenderer turns a notice into the text the window shows for it, in lang.
type NoticeRenderer func(lang i18n.Language, notice contracts.Notice) (string, error)

// Notices sets how the window renders the notices it receives. A caller that owns
// a notice catalogue passes its renderer here.
func Notices(render NoticeRenderer) Option {
	return func(m *model) { m.notices = render }
}

// Logger sends the warnings of the window to log instead of the process default logger.
func Logger(log *slog.Logger) Option {
	return func(m *model) { m.log = log }
}

func (m *model) logger() *slog.Logger {
	if m.log == nil {
		return slog.Default()
	}
	return m.log
}

// OpenOn opens the window on a named session and sends text there as its first
// message. An empty text opens the session and sends nothing, which is how a
// caller says "show me this one" without starting a turn.
func OpenOn(session, text string) Option {
	return func(m *model) { m.beginOpen(session, text) }
}
