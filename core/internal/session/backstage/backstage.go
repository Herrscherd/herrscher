// Package backstage reads what a session and its sub-agents told each other: briefs, reports and messages the operator did not write.
package backstage

import (
	"context"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

// Closed is a sub-agent that ended and left its archived transcript. Person is who it worked for, empty when nobody was recorded.
type Closed struct {
	Name       string
	Transcript string
	Person     string
}

// Session is what a reading needs of a recorded session.
type Session struct {
	Person string
	Closed []Closed
}

// Record reads the recorded sessions and their transcripts. Exchanges returns the newest entries a session wrote to another, every one when newest is 0, with the number of lines it could not read.
type Record interface {
	Find(name string) (Session, bool)
	Children(name string) []string
	Exchanges(transcript string, newest int) ([]transcripts.Entry, int)
}

// Readable tells whether the caller may read a session. An error is a failure to decide, not a refusal.
type Readable func(ctx context.Context, session string) (bool, error)

// Line is one message between two sessions.
type Line struct {
	Date string
	From string
	To   string
	Kind exchange.Genre
	Text string
}

// View is what the caller may read around Session. Hidden tells that some of it was left out, Truncated that older lines were.
type View struct {
	Session    string
	Limit      int
	Truncated  bool
	Hidden     bool
	Unreadable int
	Lines      []Line
}

// Reader reads the backstage of a session.
type Reader struct {
	record   Record
	readable Readable
}

// New returns a Reader over record that shows what readable admits.
func New(record Record, readable Readable) *Reader {
	return &Reader{record: record, readable: readable}
}

// Read returns the newest lines told around session and its descendants, in time order, at most limit of them or every one when limit is 0.
func (r *Reader) Read(ctx context.Context, session string, limit int) (View, error) {
	if _, found := r.record.Find(session); !found {
		return View{}, &roster.NotFoundError{Name: session}
	}
	reading := &reading{Reader: r, view: View{Session: session, Limit: limit}}
	if err := reading.walk(ctx, session); err != nil {
		return View{}, err
	}
	return reading.finish(), nil
}

type reading struct {
	*Reader

	view View
}

func (r *reading) walk(ctx context.Context, root string) error {
	waiting := []string{root}
	seen := map[string]bool{root: true}
	for len(waiting) > 0 {
		node := waiting[0]
		waiting = waiting[1:]
		if err := r.visit(ctx, node); err != nil {
			return err
		}
		for _, child := range r.record.Children(node) {
			if !seen[child] {
				seen[child] = true
				waiting = append(waiting, child)
			}
		}
	}
	return nil
}

func (r *reading) visit(ctx context.Context, node string) error {
	readable, err := r.readable(ctx, node)
	if err != nil {
		return err
	}
	if readable {
		r.read(node, node)
	} else {
		r.view.Hidden = true
	}
	session, _ := r.record.Find(node)
	for _, agent := range session.Closed {
		if readable && (agent.Person == "" || agent.Person == session.Person) {
			r.read(agent.Name, agent.Transcript)
		} else {
			r.view.Hidden = true
		}
	}
	return nil
}

func (r *reading) read(owner, transcript string) {
	entries, unreadable := r.record.Exchanges(transcript, r.probe())
	r.view.Unreadable += unreadable
	for idx := range entries {
		entry := &entries[idx]
		r.view.Lines = append(r.view.Lines, Line{Date: entry.Ts, From: entry.From, To: owner, Kind: entry.Genre, Text: entry.Text})
	}
}

func (r *reading) probe() int {
	if r.view.Limit == 0 {
		return 0
	}
	return r.view.Limit + 1
}

func (r *reading) finish() View {
	view := r.view
	slices.SortStableFunc(view.Lines, func(earlier, later Line) int {
		return earlier.at().Compare(later.at())
	})
	if excess := len(view.Lines) - view.Limit; view.Limit > 0 && excess > 0 {
		view.Truncated = true
		view.Lines = view.Lines[excess:]
	}
	return view
}

func (l Line) at() time.Time {
	parsed, err := time.Parse(time.RFC3339Nano, l.Date)
	if err != nil {
		return time.Time{}
	}
	return parsed
}
