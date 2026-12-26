package sessionforge

import (
	"context"
	"regexp"
	"strconv"
	"time"
	"unicode"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/forge"
)

const (
	mentionLimit          = 5
	mentionTitleBytes     = 200
	mentionBodyBytes      = 1200
	mentionCheckLimit     = 20
	mentionCheckNameBytes = 120
	mentionPatience       = 3 * time.Second
	mentionPrefixRunes    = "#./-"
	mentionSuffixRunes    = "-"
)

// MentionNumbers lists the numbers a message names with a bare #, without a prefix, at most mentionLimit of them and each once.
func MentionNumbers(text string) []int {
	seen := make(map[int]bool)
	var numbers []int
	for _, location := range mentionExpression().FindAllStringSubmatchIndex(text, -1) {
		if len(numbers) == mentionLimit {
			break
		}
		number, ok := bareMentionNumber(text, location)
		if !ok || seen[number] {
			continue
		}
		seen[number] = true
		numbers = append(numbers, number)
	}
	return numbers
}

func mentionExpression() *regexp.Regexp {
	return regexp.MustCompile(`([\p{L}\p{N}_./-]*)#([0-9]+)`)
}

func bareMentionNumber(text string, location []int) (int, bool) {
	if location[3] > location[2] || precededByMention(text, location[0]) || followedByMention(text, location[5]) {
		return 0, false
	}
	number, err := strconv.Atoi(text[location[4]:location[5]])
	return number, err == nil && number > 0
}

func precededByMention(text string, start int) bool {
	before, _ := utf8.DecodeLastRuneInString(text[:start])
	return before != utf8.RuneError && (isMentionWord(before) || containsRune(mentionPrefixRunes, before))
}

func followedByMention(text string, end int) bool {
	after, _ := utf8.DecodeRuneInString(text[end:])
	return after != utf8.RuneError && (isMentionWord(after) || containsRune(mentionSuffixRunes, after))
}

func isMentionWord(char rune) bool {
	return unicode.IsLetter(char) || unicode.IsDigit(char) || char == '_'
}

func containsRune(set string, char rune) bool {
	for _, member := range set {
		if member == char {
			return true
		}
	}
	return false
}

// MentionFacts reads what the forge says of the numbered items of the repository whose clone is at dir, the ones it can read in time, in the order given.
func (d *Desk) MentionFacts(ctx context.Context, dir string, numbers []int) []contracts.TurnMention {
	ctx, cancel := context.WithTimeout(ctx, mentionPatience)
	defer cancel()
	tracker, err := d.projectOrigin(ctx, dir)
	if err != nil {
		return nil
	}
	facts := make([]contracts.TurnMention, 0, len(numbers))
	for _, number := range numbers {
		if fact, ok := tracker.mentionOf(ctx, number); ok {
			facts = append(facts, fact)
		}
	}
	return facts
}

func (o origin) mentionOf(ctx context.Context, number int) (contracts.TurnMention, bool) {
	ref, err := contracts.NewIssueRef(o.repo, number)
	if err != nil {
		return contracts.TurnMention{}, false
	}
	issue, err := o.forge.Issue(ctx, ref)
	if err != nil {
		return contracts.TurnMention{}, false
	}
	if issue.IsPullRequest {
		return o.pullMention(ctx, number)
	}
	state, ok := issueMentionState(issue.State)
	if !ok {
		return contracts.TurnMention{}, false
	}
	return contracts.TurnMention{
		Repo:   o.repo.String(),
		Number: number,
		Kind:   contracts.MentionIssue,
		State:  state,
		Title:  clipText(issue.Title, mentionTitleBytes),
		Body:   clipText(issue.Body, mentionBodyBytes),
	}, true
}

func (o origin) pullMention(ctx context.Context, number int) (contracts.TurnMention, bool) {
	ref, err := contracts.NewPullRequestRef(o.repo, number)
	if err != nil {
		return contracts.TurnMention{}, false
	}
	pull, err := o.forge.PullRequest(ctx, ref, contracts.Revision(""))
	if err != nil {
		return contracts.TurnMention{}, false
	}
	state, ok := pullMentionState(pull.State)
	if !ok {
		return contracts.TurnMention{}, false
	}
	fact := contracts.TurnMention{
		Repo:   o.repo.String(),
		Number: number,
		Kind:   contracts.MentionPullRequest,
		State:  state,
		Title:  clipText(pull.Title, mentionTitleBytes),
	}
	if pull.State == contracts.PullRequestOpen {
		fact.Checks = o.checksOf(ctx, pull.HeadSHA)
	}
	return fact, true
}

func (o origin) checksOf(ctx context.Context, head contracts.CommitSHA) []contracts.TurnCheck {
	checks, _, err := forge.CollectUpTo(ctx, mentionCheckLimit, keepEveryCheck, func(ctx context.Context, page contracts.PageRequest) (contracts.Page[contracts.Check], error) {
		return o.forge.Checks(ctx, o.repo, head, page)
	})
	if err != nil {
		return nil
	}
	turnChecks := make([]contracts.TurnCheck, 0, len(checks))
	for _, check := range checks {
		turnChecks = append(turnChecks, contracts.TurnCheck{Name: clipText(check.Name, mentionCheckNameBytes), State: checkMentionState(check)})
	}
	return turnChecks
}

func keepEveryCheck(contracts.Check) bool { return true }

func issueMentionState(state contracts.IssueState) (contracts.MentionState, bool) {
	if state == contracts.IssueOpen {
		return contracts.MentionOpen, true
	}
	if state == contracts.IssueClosed {
		return contracts.MentionClosed, true
	}
	return "", false
}

func pullMentionState(state contracts.PullRequestState) (contracts.MentionState, bool) {
	if state == contracts.PullRequestOpen {
		return contracts.MentionOpen, true
	}
	if state == contracts.PullRequestMerged {
		return contracts.MentionMerged, true
	}
	if state == contracts.PullRequestClosed {
		return contracts.MentionClosed, true
	}
	return "", false
}

func checkMentionState(check contracts.Check) contracts.MentionCheckState {
	if check.Status != contracts.CheckCompleted {
		return contracts.MentionCheckPending
	}
	if check.Conclusion == contracts.ConclusionActionRequired {
		return contracts.MentionCheckActionRequired
	}
	if check.Conclusion == contracts.ConclusionSuccess || check.Conclusion == contracts.ConclusionNeutral || check.Conclusion == contracts.ConclusionSkipped {
		return contracts.MentionCheckPassed
	}
	if check.Conclusion == contracts.ConclusionNone {
		return contracts.MentionCheckPending
	}
	return contracts.MentionCheckFailed
}

func clipText(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}
