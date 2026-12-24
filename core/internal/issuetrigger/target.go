package issuetrigger

import (
	"maps"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/config"
)

// Target is one repository with the filters that open sessions for it, read every Period.
type Target struct {
	Repo    contracts.ForgeRepoRef
	Agent   string
	Period  time.Duration
	Filters []Filter
}

// Targets returns the configured triggers sorted by repository, none when the config declares none.
func Targets(triggers map[string]config.IssueTriggerConfig) ([]Target, error) {
	targets := make([]Target, 0, len(triggers))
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
		filters, err := filtersOf(trigger)
		if err != nil {
			return nil, err
		}
		targets = append(targets, Target{Repo: repo, Agent: trigger.Agent, Period: period, Filters: filters})
	}
	return targets, nil
}

func filtersOf(trigger config.IssueTriggerConfig) ([]Filter, error) {
	var filters []Filter
	for _, label := range trigger.Labels {
		filters = append(filters, LabelFilter(strings.TrimSpace(label)))
	}
	for _, mention := range trigger.Mentions {
		login, err := contracts.ParseForgeLogin(strings.TrimSpace(mention))
		if err != nil {
			return nil, err
		}
		filters = append(filters, MentionFilter(login))
	}
	return filters, nil
}

func (t Target) selects(issue contracts.Issue, texts []string) bool {
	return slices.ContainsFunc(t.Filters, func(filter Filter) bool { return filter.Matches(issue, texts) })
}
