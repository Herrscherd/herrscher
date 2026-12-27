// Package noticefeed carries the events and the announcements of the sessions to those who listen, and keeps the last ones.
package noticefeed

import (
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

const recentLimit = 200

// Audience is who listens to the events. It is Listening once somebody can hear them.
type Audience interface {
	Publish(session string, event contracts.Event)
	Listening() bool
}

// Announcement is a notice about a session, or the summary of its last completed turn, with the person who owned the session then. Session is empty for the fleet.
type Announcement struct {
	Session string
	Owner   string
	At      time.Time
	Notice  *contracts.Notice
	Summary *contracts.TurnSummary
}

// Feed publishes to its audience and remembers the last announcements. A nil feed is silent.
type Feed struct {
	audience Audience
	ownerOf  func(session string) string

	mu     sync.Mutex
	recent []Announcement
}

// New returns a feed for audience that asks ownerOf who owns the session of an announcement.
func New(audience Audience, ownerOf func(session string) string) *Feed {
	return &Feed{audience: audience, ownerOf: ownerOf}
}

// Ready reports whether somebody can hear an announcement.
func (f *Feed) Ready() bool {
	return f != nil && f.audience.Listening()
}

// Publish sends event under session.
func (f *Feed) Publish(session string, event contracts.Event) {
	f.route(session, session, event)
}

// Announce tells notice to those who follow session; without a session it tells nobody.
func (f *Feed) Announce(session string, notice contracts.Notice) {
	if session == "" {
		return
	}
	f.Publish(session, contracts.Event{T: eventwire.EventNotice, Notice: &notice})
}

// Fleet tells notice to everybody.
func (f *Feed) Fleet(notice contracts.Notice) {
	f.FleetAbout("", notice)
}

// FleetAbout tells notice to everybody and remembers it as an announcement of session.
func (f *Feed) FleetAbout(session string, notice contracts.Notice) {
	f.route("", session, contracts.Event{T: eventwire.EventNotice, Notice: &notice})
}

// Recent returns the last announcements, the oldest first.
func (f *Feed) Recent() []Announcement {
	if f == nil {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.recent)
}

func (f *Feed) route(target, about string, event contracts.Event) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.remember(about, event)
	f.audience.Publish(target, event)
}

func (f *Feed) remember(about string, event contracts.Event) {
	switch {
	case event.T == eventwire.EventNotice && event.Notice != nil:
		f.keep(Announcement{Session: about, Notice: event.Notice})
	case event.T == eventwire.EventReply && event.Done && event.Outcome == "" && event.Summary != nil && about != "":
		f.recent = slices.DeleteFunc(f.recent, func(kept Announcement) bool {
			return kept.Summary != nil && kept.Session == about
		})
		f.keep(Announcement{Session: about, Summary: event.Summary})
	}
}

func (f *Feed) keep(announced Announcement) {
	if announced.Session != "" {
		announced.Owner = f.ownerOf(announced.Session)
	}
	announced.At = time.Now()
	if len(f.recent) == recentLimit {
		f.recent = slices.Delete(f.recent, 0, 1)
	}
	f.recent = append(f.recent, announced)
}
