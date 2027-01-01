package sessionforge

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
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

// Mention is an item a message names with a #. Place is what the message writes before the #, empty for the session's own project.
type Mention struct {
	Place  string
	Number int
}

// MentionsIn lists the items a message names, at most mentionLimit of them and each once, in the order written.
func MentionsIn(text string) []Mention {
	var mentions []Mention
	for _, location := range mentionExpression().FindAllStringSubmatchIndex(text, -1) {
		if len(mentions) == mentionLimit {
			break
		}
		mention, ok := mentionAt(text, location)
		if ok && !slices.Contains(mentions, mention) {
			mentions = append(mentions, mention)
		}
	}
	return mentions
}

func mentionExpression() *regexp.Regexp {
	return regexp.MustCompile(`([\p{L}\p{N}_./-]*)#(\d+)`)
}

func mentionAt(text string, location []int) (Mention, bool) {
	if precededByMention(text, location[0]) || followedByMention(text, location[5]) {
		return Mention{}, false
	}
	number, err := strconv.Atoi(text[location[4]:location[5]])
	return Mention{Place: text[location[2]:location[3]], Number: number}, err == nil && number > 0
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
	return unicode.IsLetter(char) || unicode.IsNumber(char) || char == '_'
}

func containsRune(set string, char rune) bool {
	for _, member := range set {
		if member == char {
			return true
		}
	}
	return false
}

// MentionFacts reads what the forge says of the items a message names, the ones it can read in time, in the order written. locate finds the clone of the repository a mention designates.
func (d *Desk) MentionFacts(ctx context.Context, mentions []Mention, locate func(ctx context.Context, place string) (string, bool)) []contracts.TurnMention {
	ctx, cancel := context.WithTimeout(ctx, mentionPatience)
	defer cancel()
	read := make([]*contracts.TurnMention, len(mentions))
	var running sync.WaitGroup
	for index, mention := range mentions {
		running.Go(func() {
			dir, found := locate(ctx, mention.Place)
			if !found {
				return
			}
			tracker, err := d.projectOrigin(ctx, dir)
			if err != nil {
				return
			}
			if fact, ok := tracker.mentionOf(ctx, mention.Number); ok {
				read[index] = &fact
			}
		})
	}
	running.Wait()
	return distinctFacts(read)
}

func distinctFacts(read []*contracts.TurnMention) []contracts.TurnMention {
	facts := make([]contracts.TurnMention, 0, len(read))
	for _, fact := range read {
		if fact == nil || slices.ContainsFunc(facts, func(kept contracts.TurnMention) bool {
			return kept.Repo == fact.Repo && kept.Number == fact.Number
		}) {
			continue
		}
		facts = append(facts, *fact)
	}
	return facts
}

func (o origin) mentionOf(ctx context.Context, number int) (contracts.TurnMention, bool) {
	ref, err := contractsforge.NewIssueRef(o.repo, number)
	if err != nil {
		return contracts.TurnMention{}, false
	}
	issue, err := o.forge.Issue(ctx, ref)
	if err != nil {
		return contracts.TurnMention{}, false
	}
	if issue.IsPullRequest {
		return o.pullMention(ctx, number, issue.Body)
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

func (o origin) pullMention(ctx context.Context, number int, description string) (contracts.TurnMention, bool) {
	ref, err := contractsforge.NewPullRequestRef(o.repo, number)
	if err != nil {
		return contracts.TurnMention{}, false
	}
	pull, err := o.forge.PullRequest(ctx, ref, contractsforge.Revision(""))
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
		Body:   clipText(description, mentionBodyBytes),
	}
	if pull.State == contracts.PullRequestOpen {
		fact.Checks = o.checksOf(ctx, pull.HeadSHA)
	}
	return fact, true
}

func (o origin) checksOf(ctx context.Context, head contractsforge.CommitSHA) []contracts.TurnCheck {
	checks, _, err := forge.CollectUpTo(ctx, mentionCheckLimit, keepEveryCheck, func(ctx context.Context, page contractsforge.PageRequest) (contractsforge.Page[contractsforge.Check], error) {
		return o.forge.Checks(ctx, o.repo, head, page)
	})
	if err != nil {
		return nil
	}
	turnChecks := make([]contracts.TurnCheck, 0, len(checks))
	for i := range checks {
		turnChecks = append(turnChecks, contracts.TurnCheck{Name: clipText(checks[i].Name, mentionCheckNameBytes), State: checkMentionState(checks[i])})
	}
	return turnChecks
}

func keepEveryCheck(contractsforge.Check) bool { return true }

func issueMentionState(state contractsforge.IssueState) (contracts.MentionState, bool) {
	if state == contractsforge.IssueOpen {
		return contracts.MentionOpen, true
	}
	if state == contractsforge.IssueClosed {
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

func checkMentionState(check contractsforge.Check) contracts.MentionCheckState {
	if check.Status != contractsforge.CheckCompleted {
		return contracts.MentionCheckPending
	}
	if check.Conclusion == contractsforge.ConclusionActionRequired {
		return contracts.MentionCheckActionRequired
	}
	if check.Conclusion == contractsforge.ConclusionSuccess || check.Conclusion == contractsforge.ConclusionNeutral || check.Conclusion == contractsforge.ConclusionSkipped {
		return contracts.MentionCheckPassed
	}
	if check.Conclusion == contractsforge.ConclusionNone {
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
