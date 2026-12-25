package warntest

import (
	"log/slog"
	"strings"
	"sync"
	"testing"
)

const notConfirmed = "not all confirmed"

// Log holds the lines a logger wrote.
type Log struct {
	buf  Buffer
	hook func(line string)
}

// Write hands the line to the hook, then keeps it.
func (l *Log) Write(line []byte) (int, error) {
	if l.hook != nil {
		l.hook(string(line))
	}
	return l.buf.Write(line)
}

// String returns the lines written so far.
func (l *Log) String() string {
	return l.buf.String()
}

// NewLogger returns a logger and what it writes; hook, when there is one, sees each line before it is kept.
func NewLogger(hook func(line string)) (*slog.Logger, *Log) {
	logs := &Log{hook: hook}
	return slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelInfo})), logs
}

// CaptureDefaultLog replaces the default logger until the end of the test and returns what it writes.
func CaptureDefaultLog(tb testing.TB, hook ...func(line string)) *Log {
	tb.Helper()
	var lineHook func(line string)
	if len(hook) > 0 {
		lineHook = hook[0]
	}
	logger, logs := NewLogger(lineHook)
	previous := slog.Default()
	slog.SetDefault(logger)
	tb.Cleanup(func() { slog.SetDefault(previous) })
	return logs
}

// FrozenLog is a default log that blocks on a marker until it is thawed.
type FrozenLog struct {
	// Logs holds the lines that went through.
	Logs *Log
	// Entered is closed once a line is blocked.
	Entered <-chan struct{}

	open chan struct{}
	once sync.Once
}

// FreezeLogOn captures the default log and blocks every line that holds marker.
func FreezeLogOn(tb testing.TB, marker string) *FrozenLog {
	tb.Helper()
	entered := make(chan struct{})
	frozen := &FrozenLog{Entered: entered, open: make(chan struct{})}
	var enter sync.Once
	tb.Cleanup(frozen.Thaw)
	frozen.Logs = CaptureDefaultLog(tb, func(line string) {
		if strings.Contains(line, marker) {
			enter.Do(func() { close(entered) })
			<-frozen.open
		}
	})
	return frozen
}

// Thaw lets every line through.
func (f *FrozenLog) Thaw() {
	f.once.Do(func() { close(f.open) })
}

// NotConfirmedLines returns the lines of text that count the warnings lost or not confirmed.
func NotConfirmedLines(text string) []string {
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		if strings.Contains(line, notConfirmed) {
			lines = append(lines, line)
		}
	}
	return lines
}

// Field returns the value of key in a line of the log, or an empty text.
func Field(line, key string) string {
	for field := range strings.FieldsSeq(line) {
		if value, found := strings.CutPrefix(field, key+"="); found {
			return value
		}
	}
	return ""
}
