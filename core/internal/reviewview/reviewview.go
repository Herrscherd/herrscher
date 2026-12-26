// Package reviewview holds the shapes a review takes in the answers of the commands: threads, notes and what a session
// knows of its work before a pull request.
package reviewview

import "time"

// Thread is one review thread.
type Thread struct {
	ID       string    `json:"id"`
	Path     string    `json:"path"`
	Line     int       `json:"line"`
	Resolved bool      `json:"resolved"`
	Comments []Comment `json:"comments"`
}

// Comment is one comment of a review thread.
type Comment struct {
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	Reviewer  bool      `json:"reviewer"`
	Mine      *bool     `json:"mine,omitempty"`
}

// Note is what an agent left on one line of its own work.
type Note struct {
	ID        string    `json:"id"`
	Path      string    `json:"path"`
	Line      int       `json:"line"`
	Agent     string    `json:"agent"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

// Axis is one axis of a review with its count of blocking remarks.
type Axis struct {
	Axis     string `json:"axis"`
	Blocking int    `json:"blocking"`
}

// Check is the last run of the checks of a session.
type Check struct {
	Command string `json:"command"`
	State   string `json:"state"`
}

// PreReview is the review a session recorded before its pull request.
type PreReview struct {
	Axes  []Axis `json:"axes,omitempty"`
	Check *Check `json:"check,omitempty"`
}

// Local is the review of a session that no forge holds yet.
type Local struct {
	Notes     []Note     `json:"notes,omitempty"`
	Threads   []Thread   `json:"threads,omitempty"`
	PreReview *PreReview `json:"preReview,omitempty"`
}
