package warnsink

import (
	"log/slog"
	"slices"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/obs"
)

type namedLine struct {
	key  string
	line func(logger *slog.Logger)
}

type boundedLog struct {
	mu      sync.Mutex
	logger  *slog.Logger
	notes   []namedLine
	tally   tally
	running bool
	idle    []chan struct{}
}

func (l *boundedLog) logWriteFailure(_ int, err error) {
	obs.LogCleanupTo(l.logger, err)
}

func (l *boundedLog) count(added tally) {
	if added == (tally{}) {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.tally.lost += added.lost
	l.tally.unconfirmed += added.unconfirmed
	l.startLocked()
}

func (l *boundedLog) reserve(key string, line func(logger *slog.Logger)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if index := slices.IndexFunc(l.notes, func(note namedLine) bool { return note.key == key }); index >= 0 {
		l.notes[index].line = line
	} else {
		l.notes = append(l.notes, namedLine{key: key, line: line})
	}
	l.startLocked()
}

func (l *boundedLog) drain(budget <-chan struct{}) bool {
	l.mu.Lock()
	if !l.running {
		l.mu.Unlock()
		return true
	}
	idle := make(chan struct{})
	l.idle = append(l.idle, idle)
	l.mu.Unlock()
	select {
	case <-idle:
		return true
	case <-budget:
		return false
	}
}

func (l *boundedLog) startLocked() {
	if !l.running {
		l.running = true
		go l.run()
	}
}

func (l *boundedLog) run() {
	for {
		l.mu.Lock()
		line := l.takeLocked()
		if line == nil {
			l.running = false
			l.wakeIdleLocked()
			l.mu.Unlock()
			return
		}
		l.mu.Unlock()
		line(l.logger)
	}
}

func (l *boundedLog) takeLocked() func(logger *slog.Logger) {
	if counted := l.tally; counted != (tally{}) {
		l.tally = tally{}
		return counted.logTo
	}
	if len(l.notes) == 0 {
		return nil
	}
	next := l.notes[0]
	l.notes = l.notes[1:]
	return next.line
}

func (l *boundedLog) wakeIdleLocked() {
	for _, idle := range l.idle {
		close(idle)
	}
	l.idle = nil
}

func (t tally) logTo(logger *slog.Logger) {
	logger.Warn("warnings were not all confirmed when the sink closed", "lost", t.lost, "unconfirmed", t.unconfirmed)
}
