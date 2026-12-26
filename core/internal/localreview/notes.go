package localreview

import (
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Bounds of the comments a session keeps: MaxMessages counts comments and replies together.
const (
	MaxMessages     = 400
	MaxCommentBytes = 4000

	commentPrefix = "c"
)

var (
	// ErrLimit reports a session whose comments and replies already reach MaxMessages.
	ErrLimit = errors.New("the session has too many line comments and replies")
	// ErrEmpty reports a comment or reply whose text is empty.
	ErrEmpty = errors.New("the line comment text is empty")
	// ErrTooLong reports a comment or reply whose text is longer than MaxCommentBytes.
	ErrTooLong = errors.New("the line comment text is too long")
	// ErrPath reports a path that is empty or leaves the repository.
	ErrPath = errors.New("the line comment path is not inside the repository")
	// ErrLine reports a line that is not a positive number.
	ErrLine = errors.New("the line comment line is not a positive number")
	// ErrMissing reports an identifier that no comment of the session has.
	ErrMissing = errors.New("no line comment of the session has this identifier")
	// ErrPersonThread reports an agent that tries to resolve a thread a person opened.
	ErrPersonThread = errors.New("an agent cannot resolve a thread opened by a person")
)

// Author is who writes a line comment: the agent of a session, or a person.
type Author struct {
	Name  string
	Agent bool
}

// Comment is a comment a session keeps on one line of its worktree, with the replies that follow it.
type Comment struct {
	ID        string    `json:"id"`
	Path      string    `json:"path"`
	Line      int       `json:"line"`
	Author    string    `json:"author"`
	ByAgent   bool      `json:"byAgent,omitempty"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	Resolved  bool      `json:"resolved,omitempty"`
	Replies   []Reply   `json:"replies,omitempty"`
}

// Reply is one answer to a line comment.
type Reply struct {
	Author    string    `json:"author"`
	ByAgent   bool      `json:"byAgent,omitempty"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

// Remark is what an author writes on a line.
type Remark struct {
	Path string
	Line int
	Body string
}

// Notes are the comments a session keeps on the lines of its worktree. Numbered counts the comments it ever kept, so that no
// identifier is given twice. Its methods return the changed notes and leave the ones they are called on as they were.
type Notes struct {
	Comments []Comment
	Numbered int
}

// Add keeps a new comment on a line, and returns it with its identifier.
func (n Notes) Add(author Author, remark Remark, writtenAt time.Time) (Notes, Comment, error) {
	path, err := pathInside(remark.Path)
	if err != nil {
		return n, Comment{}, err
	}
	if remark.Line <= 0 {
		return n, Comment{}, ErrLine
	}
	text, err := textOf(remark.Body)
	if err != nil {
		return n, Comment{}, err
	}
	if n.full() {
		return n, Comment{}, ErrLimit
	}
	comment := Comment{
		ID:        commentPrefix + strconv.Itoa(n.Numbered+1),
		Path:      path,
		Line:      remark.Line,
		Author:    author.Name,
		ByAgent:   author.Agent,
		Body:      text,
		CreatedAt: writtenAt,
	}
	return Notes{Comments: append(slices.Clone(n.Comments), comment), Numbered: n.Numbered + 1}, comment, nil
}

// Reply adds an answer to the comment id.
func (n Notes) Reply(commentID string, author Author, body string, writtenAt time.Time) (Notes, error) {
	text, err := textOf(body)
	if err != nil {
		return n, err
	}
	return n.change(commentID, func(comment *Comment) error {
		if n.full() {
			return ErrLimit
		}
		comment.Replies = append(slices.Clone(comment.Replies), Reply{Author: author.Name, ByAgent: author.Agent, Body: text, CreatedAt: writtenAt})
		return nil
	})
}

// Resolve marks the comment id as resolved. An agent cannot resolve a thread a person opened.
func (n Notes) Resolve(commentID string, author Author) (Notes, error) {
	return n.change(commentID, func(comment *Comment) error {
		if author.Agent && !comment.ByAgent {
			return ErrPersonThread
		}
		comment.Resolved = true
		return nil
	})
}

func (n Notes) change(commentID string, apply func(comment *Comment) error) (Notes, error) {
	position := slices.IndexFunc(n.Comments, func(comment Comment) bool { return comment.ID == commentID })
	if position < 0 {
		return n, ErrMissing
	}
	changed := Notes{Comments: slices.Clone(n.Comments), Numbered: n.Numbered}
	if err := apply(&changed.Comments[position]); err != nil {
		return n, err
	}
	return changed, nil
}

func (n Notes) full() bool {
	messages := len(n.Comments)
	for idx := range n.Comments {
		messages += len(n.Comments[idx].Replies)
	}
	return messages >= MaxMessages
}

func pathInside(path string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" || !filepath.IsLocal(trimmed) {
		return "", ErrPath
	}
	return filepath.ToSlash(filepath.Clean(trimmed)), nil
}

func textOf(body string) (string, error) {
	text := strings.TrimSpace(body)
	switch {
	case text == "":
		return "", ErrEmpty
	case len(text) > MaxCommentBytes:
		return "", ErrTooLong
	}
	return text, nil
}
