// Package timeline rebuilds the tool calls of one turn from the events that carry them, the same way for the host, the transcript, the watch and the terminal.
package timeline

import (
	"errors"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/contextwindow"
)

// MaxCalls bounds the calls one turn keeps.
const MaxCalls = 4096

// MaxFieldBytes bounds the detail, the error and each path one call keeps.
const MaxFieldBytes = 4096

// MaxCommandBytes bounds the command line of one shell call the host keeps.
const MaxCommandBytes = 4096

// MaxPaths bounds the number of paths one call keeps; the rest are dropped.
const MaxPaths = 64

// ErrFull is returned by Apply once, on the first call a turn drops for MaxCalls.
var ErrFull = errors.New("timeline: the turn has more tool calls than it keeps")

// Call is one tool call of a turn, open or finished.
type Call struct {
	Measures

	ID             string                  `json:"id"`
	Tool           string                  `json:"tool"`
	Detail         string                  `json:"detail,omitempty"`
	State          contracts.ToolCallState `json:"state"`
	StartedAt      time.Time               `json:"started_at"`
	EndedAt        *time.Time              `json:"ended_at,omitempty"`
	DurationMs     *int64                  `json:"duration_ms,omitempty"`
	Error          string                  `json:"error,omitempty"`
	Tokens         int                     `json:"tokens"`
	OutputTokens   int                     `json:"output_tokens,omitempty"`
	OutputMeasured bool                    `json:"output_measured,omitempty"`
}

// Measures are the figures a backend reports about what a call did; a nil figure is one the backend did not report.
type Measures struct {
	Added   *int     `json:"added,omitempty"`
	Removed *int     `json:"removed,omitempty"`
	Paths   []string `json:"paths,omitempty"`
	Results *int     `json:"results,omitempty"`
	Files   *int     `json:"files,omitempty"`
	Lines   *int     `json:"lines,omitempty"`
}

func measuresOf(call *contracts.ToolCall) Measures {
	return Measures{Added: call.Added, Removed: call.Removed, Paths: boundedPaths(call.Paths), Results: call.Results, Files: call.Files, Lines: call.Lines}
}

func boundedPaths(paths []string) []string {
	if paths == nil {
		return nil
	}
	kept := make([]string, min(len(paths), MaxPaths))
	for i := range kept {
		kept[i] = BoundField(paths[i])
	}
	return kept
}

func (m Measures) over(later Measures) Measures {
	if later.Added != nil {
		m.Added = later.Added
	}
	if later.Removed != nil {
		m.Removed = later.Removed
	}
	if later.Paths != nil {
		m.Paths = later.Paths
	}
	if later.Results != nil {
		m.Results = later.Results
	}
	if later.Files != nil {
		m.Files = later.Files
	}
	if later.Lines != nil {
		m.Lines = later.Lines
	}
	return m
}

// Finished reports whether the call has a result.
func (c Call) Finished() bool {
	return c.EndedAt != nil
}

// OutputsByTool sums the estimated output tokens of the calls that reported a size, one entry per tool, in the order the tools first ran. A call that reported no size counts as unmeasured on its tool, and a call that reported an empty result counts as measured at zero tokens.
func OutputsByTool(calls []Call) []contextwindow.ToolOutput {
	var outputs []contextwindow.ToolOutput
	slot := make(map[string]int)
	for index := range calls {
		call := &calls[index]
		position, seen := slot[call.Tool]
		if !seen {
			position = len(outputs)
			slot[call.Tool] = position
			outputs = append(outputs, contextwindow.ToolOutput{Tool: call.Tool})
		}
		if !call.OutputMeasured {
			outputs[position].Unmeasured++
			continue
		}
		outputs[position].Calls++
		outputs[position].Tokens += call.OutputTokens
	}
	return outputs
}

// Label is the call as one line: its tool, then its detail when it has one.
func (c Call) Label() string {
	return strings.TrimSpace(c.Tool + " " + c.Detail)
}

// Recorder keeps the tool calls of one turn.
type Recorder struct {
	calls      []Call
	openIndex  map[string]int
	started    map[string]bool
	cumulative int
	mark       int
	marked     bool
	full       bool
	handed     []bool
	last       []Call
}

// Last returns the calls of the turn before the current one, the ones that ended it.
func (r *Recorder) Last() []Call {
	return slices.Clone(r.last)
}

// Apply feeds one event of the turn to the recorder, and returns a copy of the call it started or finished, whether it touched a call, and ErrFull on the first call the turn cannot keep.
func (r *Recorder) Apply(event contracts.Event) (Call, bool, error) {
	switch {
	case event.Body.Type() == contracts.EventReset:
		r.reset()
		return Call{}, false, nil
	case event.ToolCall != nil && event.Body.Type() == contracts.EventStatus && event.ToolCall.State == contracts.ToolCallStarted:
		return r.open(event)
	case event.ToolCall != nil && event.Body.Type() == contracts.EventToolDone && event.ToolCall.State.Finished():
		call, touched := r.close(event)
		return call, touched, nil
	}
	r.observeTokens(event)
	return Call{}, false, nil
}

// Calls returns the calls of the turn in the order they started, open ones included.
func (r *Recorder) Calls() []Call {
	return slices.Clone(r.calls)
}

func (r *Recorder) knows(id string) bool {
	return r.started[id]
}

func (r *Recorder) drain() []Call {
	return r.hand(false)
}

func (r *Recorder) end() []Call {
	return r.hand(true)
}

// Handover names the event at which a surface takes the finished calls of a turn, before the turn ends.
type Handover int

// The surfaces hand their finished calls over at a tool done or at a gap.
const (
	AtToolDone Handover = iota + 1
	AtGap
)

func (h Handover) hands(event contracts.Event) bool {
	switch h {
	case AtToolDone:
		return event.Body.Type() == contracts.EventToolDone
	case AtGap:
		return event.Body.Type() == contracts.EventGap
	}
	return false
}

// Settle feeds one event of a turn and returns the calls a surface writes for it: the finished calls at the handover, or every call still unreturned once the turn ends, after which the recorder starts over.
func (r *Recorder) Settle(event contracts.Event, handover Handover) ([]Call, error) {
	_, _, err := r.Apply(event)
	switch {
	case handover.hands(event):
		return r.drain(), err
	case endsTurn(event):
		turn := r.Calls()
		calls := r.end()
		*r = Recorder{last: turn}
		return calls, err
	}
	return nil, err
}

func endsTurn(event contracts.Event) bool {
	switch event.T {
	case contracts.EventReply:
		return event.Done
	case contracts.EventAbandoned:
		return true
	case contracts.EventClosed:
		return event.Value != contracts.ClosedRenamed
	}
	return false
}

// Replays reports whether the event starts a call the turn already knows, a replay that adds nothing to the turn.
func (r *Recorder) Replays(event contracts.Event) bool {
	return event.Body.Type() == contracts.EventStatus && event.ToolCall != nil && r.knows(event.ToolCall.ID)
}

func (r *Recorder) hand(open bool) []Call {
	var handed []Call
	for index := range r.calls {
		if r.handed[index] || (!open && !r.calls[index].Finished()) {
			continue
		}
		r.handed[index] = true
		handed = append(handed, r.calls[index])
	}
	return handed
}

func (r *Recorder) reset() {
	r.openIndex = nil
	r.started = nil
}

func (r *Recorder) open(event contracts.Event) (Call, bool, error) {
	call := event.ToolCall
	if r.started[call.ID] {
		return Call{}, false, nil
	}
	if len(r.calls) >= MaxCalls {
		if r.full {
			return Call{}, false, nil
		}
		r.full = true
		return Call{}, false, ErrFull
	}
	if r.started == nil {
		r.started = make(map[string]bool)
		r.openIndex = make(map[string]int)
	}
	r.started[call.ID] = true
	r.observeTokens(event)
	entry := Call{ID: call.ID, Tool: call.Tool, Detail: BoundField(call.Detail), State: contracts.ToolCallStarted, StartedAt: call.At, Tokens: r.tokensSinceMark(), Measures: measuresOf(call)}
	r.setMark()
	r.calls = append(r.calls, entry)
	r.handed = append(r.handed, false)
	r.openIndex[call.ID] = len(r.calls) - 1
	return entry, true, nil
}

func (r *Recorder) close(event contracts.Event) (Call, bool) {
	call := event.ToolCall
	index, open := r.openIndex[call.ID]
	if !open {
		return Call{}, false
	}
	r.observeTokens(event)
	entry := &r.calls[index]
	ended := call.At
	elapsed := ended.Sub(entry.StartedAt).Milliseconds()
	entry.State = call.State
	entry.Error = BoundField(call.Error)
	entry.EndedAt = &ended
	entry.DurationMs = &elapsed
	entry.Measures = entry.over(measuresOf(call))
	if call.OutputBytes != nil {
		entry.OutputMeasured = true
		entry.OutputTokens = outputTokens(*call.OutputBytes)
	}
	delete(r.openIndex, call.ID)
	r.setMark()
	return *entry, true
}

// BoundField cuts text to MaxFieldBytes at the last whole character under the bound.
func BoundField(text string) string {
	return boundTo(text, MaxFieldBytes)
}

// BoundCommand cuts a command line to MaxCommandBytes at the last whole character under the bound.
func BoundCommand(text string) string {
	return boundTo(text, MaxCommandBytes)
}

func boundTo(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return strings.Clone(text[:cut])
}

func outputTokens(size int) int {
	return contextwindow.EstimateBytes(size)
}

func (r *Recorder) tokensSinceMark() int {
	if !r.marked {
		return 0
	}
	return r.cumulative - r.mark
}

func (r *Recorder) observeTokens(event contracts.Event) {
	if reportsCount(event) {
		r.cumulative = event.Tokens
	}
}

func reportsCount(event contracts.Event) bool {
	return carriesTokens(event.T) && ReportsCount(event.Tokens)
}

// ReportsCount reports whether a figure from the backend replaces the running one: only a strictly positive, finite figure does, so zero, negative, NaN and infinite figures report nothing.
func ReportsCount[N int | float64](figure N) bool {
	return strictlyPositive(figure) && finite(figure)
}

func strictlyPositive[N int | float64](figure N) bool {
	return figure > 0
}

func finite[N int | float64](figure N) bool {
	if value, isFloat := any(figure).(float64); isFloat {
		return !math.IsInf(value, 0)
	}
	return true
}

func (r *Recorder) setMark() {
	r.mark = r.cumulative
	r.marked = true
}

func carriesTokens(eventType string) bool {
	switch eventType {
	case contracts.EventChunk, contracts.EventThinking, contracts.EventStatus, contracts.EventToolDone, contracts.EventReply:
		return true
	}
	return false
}
