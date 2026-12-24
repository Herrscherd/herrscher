package connection

import (
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const questionTTL = 24 * time.Hour

// Answer is what a manager of a connection says to someone who asks for it.
type Answer uint8

// The answers: the next use only, a share that lasts, or a refusal.
const (
	AnswerOnce Answer = iota + 1
	AnswerAlways
	AnswerDeny
)

// Answers lists the answers an access question takes.
func Answers() []Answer {
	return []Answer{AnswerOnce, AnswerAlways, AnswerDeny}
}

// String is the word that names the answer.
func (a Answer) String() string {
	switch a {
	case AnswerOnce:
		return "once"
	case AnswerAlways:
		return "always"
	case AnswerDeny:
		return "deny"
	}
	return ""
}

// AnswerNamed returns the answer a word names.
func AnswerNamed(word string) (Answer, bool) {
	for _, answer := range Answers() {
		if answer.String() == word {
			return answer, true
		}
	}
	return 0, false
}

// Question asks the managers of a connection to let a person use it at a level. Session is where it was shown, and is empty when none of them had one open.
type Question struct {
	ID         string
	Connection string
	Person     string
	Level      contracts.Level
	Origin     string
	Session    string
	Asked      time.Time
	Expires    time.Time
}

func (q *Question) sameRequest(other *Question) bool {
	return q.Connection == other.Connection && q.Person == other.Person && q.Level == other.Level
}

type questions struct {
	mu    sync.Mutex
	clock func() time.Time
	open  map[string]*Question
}

func newQuestions(clock func() time.Time) *questions {
	return &questions{clock: clock, open: make(map[string]*Question)}
}

func (q *questions) add(question *Question) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pruneLocked()
	for _, held := range q.open {
		if held.sameRequest(question) {
			return false
		}
	}
	q.open[question.ID] = question
	return true
}

func (q *questions) has(questionID string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pruneLocked()
	_, found := q.open[questionID]
	return found
}

func (q *questions) take(questionID string) (*Question, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pruneLocked()
	question, found := q.open[questionID]
	delete(q.open, questionID)
	return question, found
}

func (q *questions) restore(question *Question) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.open[question.ID] = question
}

func (q *questions) pending() []*Question {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pruneLocked()
	waiting := make([]*Question, 0, len(q.open))
	for _, question := range q.open {
		waiting = append(waiting, question)
	}
	return waiting
}

func (q *questions) pruneLocked() {
	now := q.clock()
	for questionID, question := range q.open {
		if !now.Before(question.Expires) {
			delete(q.open, questionID)
		}
	}
}
