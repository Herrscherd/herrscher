package agent

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxSoulPromptRunes is the longest phrase or soul a draft takes as input.
const MaxSoulPromptRunes = 2000

// SoulDraftTimeout bounds the turn that writes a soul.
const SoulDraftTimeout = 2 * time.Minute

const codeFence = "```"

// ErrSoulPromptEmpty reports a phrase or soul that is blank.
var ErrSoulPromptEmpty = errors.New("agent: soul prompt is empty")

// ErrSoulDraftEmpty reports a draft that is blank once its fences are stripped.
var ErrSoulDraftEmpty = errors.New("agent: soul draft is empty")

// SoulPromptTooLongError reports a phrase or soul longer than the limit of a draft.
type SoulPromptTooLongError struct {
	Runes int
	Limit int
}

// Error describes the refusal.
func (e *SoulPromptTooLongError) Error() string {
	return "agent: soul prompt is too long"
}

// SoulDraftTooLongError reports a drafted soul longer than the soul budget of the agents.
type SoulDraftTooLongError struct {
	Runes int
	Limit int
}

// Error describes the refusal.
func (e *SoulDraftTooLongError) Error() string {
	return "agent: soul draft is too long"
}

// SoulDayCapError reports that the spend of the day already reaches the day cap, so a draft is refused.
type SoulDayCapError struct {
	Cap   float64
	Spent float64
}

// Error describes the refusal.
func (e *SoulDayCapError) Error() string {
	return "agent: day cost cap reached"
}

// CheckSoulInput refuses a phrase or a soul that is empty or longer than MaxSoulPromptRunes.
func CheckSoulInput(text string) error {
	if strings.TrimSpace(text) == "" {
		return ErrSoulPromptEmpty
	}
	if runes := utf8.RuneCountInString(text); runes > MaxSoulPromptRunes {
		return &SoulPromptTooLongError{Runes: runes, Limit: MaxSoulPromptRunes}
	}
	return nil
}

// CheckSoulDay refuses a draft when the spend of the day reaches the day cap. A cap of zero or less is no cap.
func CheckSoulDay(dayCap, spent float64) error {
	if dayCap > 0 && spent >= dayCap {
		return &SoulDayCapError{Cap: dayCap, Spent: spent}
	}
	return nil
}

// Draft returns the soul a model wrote, its code fences stripped. It refuses an empty draft and one longer than the soul budget.
func (r *Roster) Draft(answer string) (string, error) {
	soul := stripCodeFence(answer)
	if strings.TrimSpace(soul) == "" {
		return "", ErrSoulDraftEmpty
	}
	limit := r.needs.Store.userBudget
	if runes := utf8.RuneCountInString(soul); limit > 0 && runes > limit {
		return "", &SoulDraftTooLongError{Runes: runes, Limit: limit}
	}
	return soul, nil
}

func stripCodeFence(text string) string {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, codeFence) || !strings.HasSuffix(trimmed, codeFence) || len(trimmed) < 2*len(codeFence) {
		return trimmed
	}
	inner := trimmed[len(codeFence) : len(trimmed)-len(codeFence)]
	if newline := strings.IndexByte(inner, '\n'); newline >= 0 && !strings.Contains(inner[:newline], " ") {
		inner = inner[newline+1:]
	}
	return strings.TrimSpace(inner)
}
