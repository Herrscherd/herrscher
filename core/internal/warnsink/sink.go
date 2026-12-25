// Package warnsink writes warnings one at a time to a writer that may stay blocked, never makes those who warn wait longer than a budget, and counts what it lost.
package warnsink

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"slices"
	"sync/atomic"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	queueLimit = 256
	queueBytes = 256 << 10
	entryBytes = 4 << 10
	// WriteBudget is how long a write may take before those who warn stop waiting for it.
	WriteBudget  = 250 * time.Millisecond
	commandLimit = 64
)

var (
	// ErrAbandoned reports a warning that was lost.
	ErrAbandoned = localized.NewSentinel(clitext.HostFaultWarningAbandoned, "the warning writer stayed blocked: the warning was lost")
	// ErrLate reports a warning still waiting when its budget ended.
	ErrLate = localized.NewSentinel(clitext.HostFaultWarningLate, "the warning writer stayed blocked: the warning is not confirmed")
)

// Await waits for one warning to be written until budget closes, and tells how it ended.
type Await func(budget <-chan struct{}) error

type warning struct {
	data   []byte
	direct bool
	done   chan struct{}
	err    error
}

type inflightWrite struct {
	entry   *warning
	lost    int
	stalled bool
}

func (w *inflightWrite) isSummary() bool {
	return w.entry == nil
}

type verdict struct {
	err  error
	lost int
}

type tally struct {
	lost        int
	unconfirmed int
}

type quietness struct {
	idle         <-chan struct{}
	stalledWrite <-chan struct{}
}

// Sink serialises the warnings of a daemon.
type Sink struct {
	out         io.Writer
	lines       Lines
	commands    chan func()
	running     atomic.Bool
	queue       []*warning
	queuedBytes int
	inflight    *inflightWrite
	idle        []chan struct{}
	dropped     int
	reported    int
	closed      bool
	sealed      bool
	finished    chan struct{}
	lastLogged  chan struct{}
	idleWait    time.Duration
	budget      time.Duration
	log         boundedLog
}

// Lines are the sentences the sink writes or logs about itself, in the language of the moment.
type Lines struct {
	Lost         func(lost int) string
	StillRunning func() string
}

// New returns a sink that writes to out, spends at most budget on one write, and logs what it could not confirm.
func New(out io.Writer, lines Lines, logger *slog.Logger, budget time.Duration) *Sink {
	return &Sink{
		out:      Writer(out),
		lines:    lines,
		commands: make(chan func(), commandLimit),
		finished: make(chan struct{}),
		budget:   budget,
		idleWait: budget,
		log:      boundedLog{logger: logger},
	}
}

// Writer returns writer, or the standard error when there is none.
func Writer(writer io.Writer) io.Writer {
	if writer == nil {
		return os.Stderr
	}
	return writer
}

func (s *Sink) run() {
	for {
		select {
		case command := <-s.commands:
			command()
		default:
			s.running.Store(false)
			if len(s.commands) == 0 || !s.running.CompareAndSwap(false, true) {
				return
			}
		}
	}
}

func (s *Sink) dispatch(task func()) {
	s.commands <- task
	if s.running.CompareAndSwap(false, true) {
		go s.run()
	}
}

func ask[T any](sink *Sink, task func() T) T {
	reply := make(chan T, 1)
	sink.dispatch(func() { reply <- task() })
	return <-reply
}

// Write writes data within the budget of the sink.
func (s *Sink) Write(data []byte) (int, error) {
	budget, stop := Budget(s.budget)
	defer stop()
	if err := s.submit(bytes.Clone(data), false)(budget); err != nil {
		return 0, err
	}
	return len(data), nil
}

// Enqueue takes data in the order it is given and returns how to wait for it.
func (s *Sink) Enqueue(data []byte) Await {
	return s.submit(data, false)
}

func (s *Sink) submit(data []byte, direct bool) Await {
	entry := &warning{data: data, direct: direct, done: make(chan struct{})}
	admitted := ask(s, func() verdict { return s.admit(entry) })
	s.logNotConfirmed(admitted.lost, 0)
	if admitted.err != nil {
		return func(<-chan struct{}) error { return admitted.err }
	}
	return func(budget <-chan struct{}) error { return s.await(entry, budget) }
}

func (s *Sink) await(entry *warning, budget <-chan struct{}) error {
	select {
	case <-entry.done:
		return entry.err
	case <-budget:
	}
	gaveUp := ask(s, func() verdict { return s.giveUp(entry) })
	s.logNotConfirmed(gaveUp.lost, 0)
	return gaveUp.err
}

func (s *Sink) admit(entry *warning) verdict {
	direct := entry.direct || s.closed
	if s.sealed {
		return verdict{err: ErrAbandoned, lost: s.lose()}
	}
	if len(entry.data) > entryBytes || len(s.queue) >= queueLimit || s.queuedBytes+len(entry.data) > queueBytes {
		return verdict{err: ErrAbandoned, lost: s.lose()}
	}
	if s.stalledInflight() {
		if direct {
			return verdict{err: ErrAbandoned, lost: s.lose()}
		}
		s.enqueue(entry)
		return verdict{err: ErrLate}
	}
	s.enqueue(entry)
	s.pump(false)
	return verdict{}
}

func (s *Sink) enqueue(entry *warning) {
	s.queue = append(s.queue, entry)
	s.queuedBytes += len(entry.data)
}

func (s *Sink) giveUp(entry *warning) verdict {
	if settled(entry) {
		return verdict{err: entry.err}
	}
	direct := entry.direct || s.closed
	if s.isInflight(entry) {
		if !direct {
			s.markStalled()
		}
		return verdict{err: ErrLate}
	}
	if !direct {
		s.markStalled()
		return verdict{err: ErrLate}
	}
	s.removeQueued(entry)
	lost := s.lose()
	finish(entry, ErrAbandoned)
	s.pump(false)
	return verdict{err: ErrAbandoned, lost: lost}
}

func (s *Sink) removeQueued(entry *warning) {
	s.queue = slices.DeleteFunc(s.queue, func(queued *warning) bool { return queued == entry })
	s.queuedBytes -= len(entry.data)
}

func (s *Sink) isInflight(entry *warning) bool {
	return s.inflight != nil && s.inflight.entry == entry
}

func (s *Sink) stalledInflight() bool {
	return s.inflight != nil && s.inflight.stalled
}

func (s *Sink) markStalled() {
	if s.inflight != nil {
		s.inflight.stalled = true
	}
}

func (s *Sink) owed() int {
	return s.dropped - s.reported
}

func (s *Sink) lose() int {
	s.dropped++
	if s.sealed {
		return s.takeDelta()
	}
	return 0
}

func (s *Sink) takeDelta() int {
	lost := s.owed()
	s.reported = s.dropped
	return lost
}

func (s *Sink) pump(summarized bool) {
	if s.inflight != nil {
		return
	}
	if !summarized && s.owed() > 0 && (len(s.queue) > 0 || s.closed) {
		s.startSummary()
		return
	}
	if len(s.queue) > 0 {
		next := s.queue[0]
		s.queue = s.queue[1:]
		s.queuedBytes -= len(next.data)
		s.start(&inflightWrite{entry: next}, next.data)
		return
	}
	s.wakeIdle()
}

func (s *Sink) startSummary() {
	lost := s.owed()
	s.reported += lost
	s.start(&inflightWrite{lost: lost}, []byte(s.lines.Lost(lost)+"\n"))
}

func (s *Sink) start(write *inflightWrite, data []byte) {
	s.inflight = write
	logged := make(chan struct{})
	s.lastLogged = logged
	go func() {
		defer close(logged)
		written, err := s.out.Write(data)
		s.log.logWriteFailure(written, err)
		lost := ask(s, func() int { return s.settle(write, err) })
		s.logNotConfirmed(lost, 0)
	}()
}

func (s *Sink) settle(write *inflightWrite, err error) int {
	s.inflight = nil
	if write.isSummary() {
		return s.settleSummary(write, err)
	}
	finish(write.entry, err)
	lost := 0
	if err != nil {
		lost = s.lose()
	}
	s.pump(false)
	return lost
}

func (s *Sink) settleSummary(write *inflightWrite, err error) int {
	lost := 0
	if err != nil {
		s.reported -= write.lost
		if s.sealed {
			lost = s.takeDelta()
		}
	}
	s.pump(true)
	return lost
}

func (s *Sink) idleSignal() <-chan struct{} {
	idle := make(chan struct{})
	if s.inflight == nil && len(s.queue) == 0 {
		close(idle)
		return idle
	}
	s.idle = append(s.idle, idle)
	return idle
}

func (s *Sink) wakeIdle() {
	for _, idle := range s.idle {
		close(idle)
	}
	s.idle = nil
}

func (s *Sink) quiet() quietness {
	return ask(s, func() quietness {
		quiet := quietness{idle: s.idleSignal()}
		if s.stalledInflight() {
			quiet.stalledWrite = s.lastLogged
		}
		return quiet
	})
}

// Flush waits for every warning taken so far, as long as within allows, and reports whether they were all written.
func (s *Sink) Flush(within func(done <-chan struct{}) bool) bool {
	quiet := s.quiet()
	if quiet.stalledWrite != nil && !waitWithin(quiet.stalledWrite, s.budget) {
		return false
	}
	return within(quiet.idle)
}

func waitWithin(done <-chan struct{}, budget time.Duration) bool {
	timer := time.NewTimer(budget)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}

// Close writes what is left within the budget, then logs what was lost.
func (s *Sink) Close() {
	if !ask(s, s.beginClose) {
		<-s.finished
		return
	}
	defer close(s.finished)
	budget, stop := Budget(s.idleWait)
	defer stop()
	s.waitIdle(budget)
	taken := ask(s, s.seal)
	s.logNotConfirmed(taken.lost, taken.unconfirmed)
	if !s.joinLastWrite() {
		note := s.lines.StillRunning()
		s.log.reserve("still-running", func(logger *slog.Logger) {
			logger.Warn("a warning write was still running when Close returned", "note", note)
		})
	}
	logged, stopLogged := Budget(s.budget)
	defer stopLogged()
	s.log.drain(logged)
}

func (s *Sink) joinLastWrite() bool {
	logged := ask(s, func() chan struct{} { return s.lastLogged })
	if logged == nil {
		return true
	}
	budget, stop := Budget(s.budget)
	defer stop()
	return waitLogged(logged, budget)
}

func waitLogged(logged, budget <-chan struct{}) bool {
	select {
	case <-budget:
		return false
	default:
	}
	select {
	case <-logged:
		return true
	case <-budget:
		return false
	}
}

func (s *Sink) beginClose() bool {
	if s.closed {
		return false
	}
	s.closed = true
	s.pump(false)
	return true
}

func (s *Sink) waitIdle(budget <-chan struct{}) {
	select {
	case <-ask(s, s.idleSignal):
	case <-budget:
	}
}

func (s *Sink) seal() tally {
	for _, entry := range s.queue {
		finish(entry, ErrAbandoned)
	}
	s.dropped += len(s.queue)
	s.queue = nil
	s.queuedBytes = 0
	taken := tally{lost: s.owed()}
	if s.inflight != nil {
		taken.unconfirmed = 1
	}
	s.reported = s.dropped
	s.sealed = true
	return taken
}

// Announce writes text ahead of its caller's next step: it is lost rather than queued behind a blocked writer.
func (s *Sink) Announce(text string) error {
	budget, stop := Budget(s.budget)
	defer stop()
	return s.submit([]byte(text+"\n"), true)(budget)
}

func settled(entry *warning) bool {
	select {
	case <-entry.done:
		return true
	default:
		return false
	}
}

func finish(entry *warning, err error) {
	entry.err = err
	close(entry.done)
}

func (s *Sink) logNotConfirmed(lost, unconfirmed int) {
	s.log.count(tally{lost: lost, unconfirmed: unconfirmed})
}

// Budget returns a channel closed once duration has passed, and the function that stops the clock.
func Budget(duration time.Duration) (<-chan struct{}, func()) {
	expired := make(chan struct{})
	timer := time.AfterFunc(duration, func() { close(expired) })
	return expired, func() { timer.Stop() }
}
