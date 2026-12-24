package host

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/termpaint"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func issueTriggerTargets(triggers map[string]config.IssueTriggerConfig) ([]issuetrigger.Target, error) {
	targets := make([]issuetrigger.Target, 0, len(triggers))
	for _, key := range slices.Sorted(maps.Keys(triggers)) {
		trigger := triggers[key]
		repo, err := contracts.ParseRepoRef(key)
		if err != nil {
			return nil, err
		}
		period, err := trigger.PollPeriod()
		if err != nil {
			return nil, err
		}
		filters, err := issueTriggerFilters(trigger)
		if err != nil {
			return nil, err
		}
		targets = append(targets, issuetrigger.Target{Repo: repo, Agent: trigger.Agent, Period: period, Filters: filters})
	}
	return targets, nil
}

func issueTriggerFilters(trigger config.IssueTriggerConfig) ([]issuetrigger.Filter, error) {
	var filters []issuetrigger.Filter
	for _, label := range trigger.Labels {
		filters = append(filters, issuetrigger.LabelFilter(strings.TrimSpace(label)))
	}
	for _, mention := range trigger.Mentions {
		login, err := contracts.ParseForgeLogin(strings.TrimSpace(mention))
		if err != nil {
			return nil, err
		}
		filters = append(filters, issuetrigger.MentionFilter(login))
	}
	return filters, nil
}

func issueTriggerTask(messages *clitext.Messages, lang languageSource) func(contracts.ForgeRepoRef, contracts.Issue) string {
	return func(_ contracts.ForgeRepoRef, issue contracts.Issue) string {
		return messages.For(lang()).Text(clitext.ServeIssueTask, map[string]any{
			"Number": issue.Ref.Number(),
			"Title":  clitext.WithoutTags(termpaint.Escape(issue.Title).String()),
			"URL":    clitext.WithoutTags(termpaint.Escape(issue.URL).String()),
			"Body":   clitext.WithoutTags(termpaint.EscapeLines(issue.Body).String()),
		})
	}
}

type issueTriggers struct {
	poller  *issuetrigger.Poller
	targets []issuetrigger.Target
}

func checkedIssueTriggerTargets(messages *clitext.Messages, triggers map[string]config.IssueTriggerConfig) ([]issuetrigger.Target, error) {
	targets, err := issueTriggerTargets(triggers)
	if err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.ServeIssueTrigger, nil)
	}
	return targets, nil
}

func newIssueTriggers(messages *clitext.Messages, options Options, targets []issuetrigger.Target, store *state.State, runningHub *hub, sessions *sessionTable, clock func() time.Time, forges *connectorHost) issueTriggers {
	poller := issuetrigger.NewPoller(store, issueTriggerOpener(forges), runningHub, sessions.Seed, issueTriggerTask(messages, options.languageSource()), clock)
	poller.SetNotifier(func(repo string, number, failures int) {
		sessions.notices.fleet(issueUndeliveredNotice(repo, number, failures))
	})
	return issueTriggers{poller: poller, targets: targets}
}

func issueUndeliveredNotice(repo string, number, failures int) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeIssueTaskUndelivered, Args: []contracts.Arg{
		contracts.Text("Issue", fmt.Sprintf("%s#%d", repo, number)),
		contracts.Count(failures),
	}}
}

func (t issueTriggers) scheduler(store *state.State, runningHub *hub, sessions *sessionTable, clock func() time.Time, tick time.Duration) *scheduler {
	return newScheduler(store, store, runningHub, sessions.Seed, clock, tick).withIssues(t.poller, t.targets)
}
