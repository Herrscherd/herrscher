package state

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/forge"
)

const (
	maxLineComments     = 200
	maxLineReplies      = 50
	maxLineCommentBytes = 4000
	lineCommentPrefix   = "c"
)

var (
	// ErrLineCommentLimit reports a session that already keeps the most line comments.
	ErrLineCommentLimit = errors.New("the session has too many line comments")
	// ErrLineCommentBody reports a comment or reply whose text is empty or too long.
	ErrLineCommentBody = errors.New("the line comment text is empty or too long")
	// ErrLineCommentPath reports a path that is empty or leaves the repository.
	ErrLineCommentPath = errors.New("the line comment path is not inside the repository")
	// ErrLineCommentLine reports a line that is not a positive number.
	ErrLineCommentLine = errors.New("the line comment line is not a positive number")
	// ErrLineCommentReplies reports a thread that already has the most replies.
	ErrLineCommentReplies = errors.New("the line comment thread has too many replies")
	// ErrLineCommentMissing reports an identifier that no comment of the session has.
	ErrLineCommentMissing = errors.New("no line comment of the session has this identifier")
	// ErrLineCommentPerson reports an agent that tries to resolve a thread a person opened.
	ErrLineCommentPerson = errors.New("an agent cannot resolve a thread opened by a person")
)

// LineAuthor is who writes a line comment: the agent of a session, or a person.
type LineAuthor struct {
	Name  string
	Agent bool
}

// LineComment is a comment a session keeps on one line of its worktree, with the replies that follow it.
type LineComment struct {
	ID        string      `json:"id"`
	Path      string      `json:"path"`
	Line      int         `json:"line"`
	Author    string      `json:"author"`
	ByAgent   bool        `json:"byAgent,omitempty"`
	Body      string      `json:"body"`
	CreatedAt time.Time   `json:"createdAt"`
	Resolved  bool        `json:"resolved,omitempty"`
	Replies   []LineReply `json:"replies,omitempty"`
}

// LineReply is one answer to a line comment.
type LineReply struct {
	Author    string    `json:"author"`
	ByAgent   bool      `json:"byAgent,omitempty"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

// PreReview is the review a session recorded before it opened its pull request: the axes it read along, at one commit.
type PreReview struct {
	Commit string              `json:"commit"`
	Axes   []forge.AxisRemarks `json:"axes"`
}

// AddLineComment keeps a new comment on a line of the session name and returns it with its identifier.
func (s *State) AddLineComment(name string, author LineAuthor, path string, line int, body string, at time.Time) (LineComment, error) {
	cleanPath, err := checkLineComment(path, line, body)
	if err != nil {
		return LineComment{}, err
	}
	text := strings.TrimSpace(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return LineComment{}, fmt.Errorf("%w: %q", errNoSession, name)
	}
	sess := &s.Sessions[idx]
	if len(sess.LineComments) >= maxLineComments {
		return LineComment{}, ErrLineCommentLimit
	}
	sess.LineCommentSeq++
	comment := LineComment{
		ID:        lineCommentPrefix + strconv.Itoa(sess.LineCommentSeq),
		Path:      cleanPath,
		Line:      line,
		Author:    author.Name,
		ByAgent:   author.Agent,
		Body:      text,
		CreatedAt: at,
	}
	previous := sess.LineComments
	sess.LineComments = append(slices.Clone(previous), comment)
	if err := s.saveLocked(); err != nil {
		sess.LineComments = previous
		sess.LineCommentSeq--
		return LineComment{}, err
	}
	return comment, nil
}

// ReplyLineComment adds an answer to the comment id of the session name.
func (s *State) ReplyLineComment(name, id string, author LineAuthor, body string, at time.Time) (LineComment, error) {
	if err := checkLineBody(body); err != nil {
		return LineComment{}, err
	}
	text := strings.TrimSpace(body)
	return s.updateLineComment(name, id, func(comment LineComment) (LineComment, error) {
		if len(comment.Replies) >= maxLineReplies {
			return comment, ErrLineCommentReplies
		}
		comment.Replies = append(slices.Clone(comment.Replies), LineReply{Author: author.Name, ByAgent: author.Agent, Body: text, CreatedAt: at})
		return comment, nil
	})
}

// ResolveLineComment marks the comment id of the session name as resolved. An agent cannot resolve a thread a person opened.
func (s *State) ResolveLineComment(name, id string, author LineAuthor) (LineComment, error) {
	return s.updateLineComment(name, id, func(comment LineComment) (LineComment, error) {
		if author.Agent && !comment.ByAgent {
			return comment, ErrLineCommentPerson
		}
		comment.Resolved = true
		return comment, nil
	})
}

func (s *State) updateLineComment(name, id string, change func(LineComment) (LineComment, error)) (LineComment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return LineComment{}, fmt.Errorf("%w: %q", errNoSession, name)
	}
	sess := &s.Sessions[idx]
	at := slices.IndexFunc(sess.LineComments, func(comment LineComment) bool { return comment.ID == id })
	if at < 0 {
		return LineComment{}, ErrLineCommentMissing
	}
	updated, err := change(sess.LineComments[at])
	if err != nil {
		return LineComment{}, err
	}
	previous := sess.LineComments
	next := slices.Clone(previous)
	next[at] = updated
	sess.LineComments = next
	if err := s.saveLocked(); err != nil {
		sess.LineComments = previous
		return LineComment{}, err
	}
	return updated, nil
}

// SetPreReview stores the review the session recorded before its pull request, replacing the last one.
func (s *State) SetPreReview(name string, review PreReview) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return fmt.Errorf("%w: %q", errNoSession, name)
	}
	sess := &s.Sessions[idx]
	previous := sess.PreReview
	sess.PreReview = &review
	if err := s.saveLocked(); err != nil {
		sess.PreReview = previous
		return err
	}
	return nil
}

func checkLineComment(path string, line int, body string) (string, error) {
	cleanPath, err := LineCommentPath(path)
	if err != nil {
		return "", err
	}
	if line <= 0 {
		return "", ErrLineCommentLine
	}
	if err := checkLineBody(body); err != nil {
		return "", err
	}
	return cleanPath, nil
}

// LineCommentPath returns the slash-separated relative path a line comment names, or ErrLineCommentPath when it leaves the repository.
func LineCommentPath(path string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" || !filepath.IsLocal(trimmed) {
		return "", ErrLineCommentPath
	}
	return filepath.ToSlash(filepath.Clean(trimmed)), nil
}

func checkLineBody(body string) error {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" || len(trimmed) > maxLineCommentBytes {
		return ErrLineCommentBody
	}
	return nil
}
