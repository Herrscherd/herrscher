package skillcmd

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/skillopening"
	"github.com/Herrscherd/herrscher/core/skills"
)

const (
	paramDays        = "days"
	defaultUsageDays = 7
	usageMaxDays     = int(skillopening.Retention / (24 * time.Hour))
)

// OpeningsReader returns the skill openings written from since to now, with the names of the day files it could not read.
type OpeningsReader func(since, now time.Time) ([]skillopening.Opening, []string, error)

// BudgetReader returns the skills budget of the named agent.
type BudgetReader func(agent string) (skills.Budget, error)

type usageWindow struct {
	days  int
	since time.Time
	now   time.Time
}

type usageRow struct {
	Name     string    `json:"name"`
	Menu     int       `json:"menuTokens"`
	Open     int       `json:"openTokens"`
	Openings int       `json:"openings"`
	Last     time.Time `json:"last,omitzero"`
	Agents   []tally   `json:"agents,omitempty"`
	Sessions []tally   `json:"sessions,omitempty"`
	Projects []tally   `json:"projects,omitempty"`
}

type tally struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

type agentWeight struct {
	Agent  string `json:"agent,omitempty"`
	Menu   int    `json:"menuTokens"`
	Budget int    `json:"budget,omitempty"`
}

type usageReport struct {
	Days    int           `json:"days"`
	Skills  []usageRow    `json:"skills"`
	Weights []agentWeight `json:"weights,omitempty"`
}

type skillMeasure struct {
	name string
	menu int
	open int
}

func (c commands) usage(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	days, err := c.usageDays(input)
	if err != nil {
		return contracts.Result{}, err
	}
	actor := c.reader(ctx)
	now := c.now()
	window := usageWindow{days: days, since: now.Add(-time.Duration(days) * 24 * time.Hour), now: now}
	var report usageReport
	if name := cli.FirstOperand("", input.Rest); name != "" {
		report, err = c.usageOf(actor, name, window)
	} else {
		report, err = c.usageOfAll(actor, window)
	}
	if err != nil {
		return contracts.Result{}, err
	}
	lang := c.Language()
	return cli.Rendered(report, func(*clitext.Messages, i18n.Language) (string, error) {
		return c.usageText(lang, report), nil
	}), nil
}

func (c commands) usageDays(input contracts.Input) (int, error) {
	raw := input.Get(paramDays)
	if raw == "" {
		return defaultUsageDays, nil
	}
	days, err := strconv.Atoi(raw)
	if err != nil || days < 1 || days > usageMaxDays {
		return 0, c.failure(err, clitext.HostFaultSkillUsageDays, clitext.Params{clitext.ParamLimit: usageMaxDays})
	}
	return days, nil
}

func (c commands) now() time.Time {
	if c.Clock == nil {
		return time.Now()
	}
	return c.Clock()
}

func (c commands) usageOf(actor authz.Actor, name string, window usageWindow) (usageReport, error) {
	skill, content, err := c.Desk.Open(actor, name)
	if err != nil {
		return usageReport{}, c.fault(name, 0, err)
	}
	defer func() { obs.LogCleanup(content.Close()) }()
	measure := skillMeasure{name: skill.Name(), menu: skills.MenuTokens(skill.Name(), skills.Describe(content.FS()))}
	if body, bodyErr := skills.BodyOf(content.FS()); bodyErr == nil {
		measure.open = skills.BodyTokens(body)
	}
	openings, err := c.openingsIn(window)
	if err != nil {
		return usageReport{}, err
	}
	report := usageReport{Days: window.days, Skills: []usageRow{rowOf(measure, openings[skill.Name()], actor.IsLocal())}}
	if !actor.IsLocal() {
		return report, nil
	}
	listing, err := c.Desk.List(actor)
	if err != nil {
		return usageReport{}, c.storageFault(name, err)
	}
	report.Weights, err = c.weightsOf(listing)
	return report, err
}

func (c commands) usageOfAll(actor authz.Actor, window usageWindow) (usageReport, error) {
	listing, err := c.Desk.List(actor)
	if err != nil {
		return usageReport{}, c.storageFault("", err)
	}
	openings, err := c.openingsIn(window)
	if err != nil {
		return usageReport{}, err
	}
	report := usageReport{Days: window.days, Skills: make([]usageRow, 0, len(listing.Skills))}
	for _, listed := range listing.Skills {
		measure := skillMeasure{name: listed.Skill.Name()}
		if !listed.Unreadable {
			measure.menu = skills.MenuTokens(listed.Skill.Name(), listed.Description)
			measure.open = listed.OpenTokens
		}
		report.Skills = append(report.Skills, rowOf(measure, openings[listed.Skill.Name()], actor.IsLocal()))
	}
	slices.SortFunc(report.Skills, func(first, second usageRow) int { return strings.Compare(first.Name, second.Name) })
	if actor.IsLocal() {
		report.Weights, err = c.weightsOf(listing)
		if err != nil {
			return usageReport{}, err
		}
	}
	return report, nil
}

func (c commands) openingsIn(window usageWindow) (map[string][]skillopening.Opening, error) {
	found, unreadable, err := c.Openings(window.since, window.now)
	if err != nil {
		return nil, c.storageFault("", err)
	}
	if len(unreadable) > 0 {
		slog.Default().Warn("skill openings unreadable; those days are not counted", "days", unreadable)
	}
	byName := make(map[string][]skillopening.Opening)
	for _, opening := range found {
		byName[opening.Skill] = append(byName[opening.Skill], opening)
	}
	return byName, nil
}

func rowOf(measure skillMeasure, openings []skillopening.Opening, local bool) usageRow {
	row := usageRow{Name: measure.name, Menu: measure.menu, Open: measure.open, Openings: len(openings)}
	for _, opening := range openings {
		if opening.Time.After(row.Last) {
			row.Last = opening.Time
		}
	}
	if local {
		row.Agents = tallyBy(openings, func(opening skillopening.Opening) string { return opening.Agent })
		row.Sessions = tallyBy(openings, func(opening skillopening.Opening) string { return opening.Session })
		row.Projects = tallyBy(openings, func(opening skillopening.Opening) string { return opening.Project })
	}
	return row
}

func tallyBy(openings []skillopening.Opening, key func(skillopening.Opening) string) []tally {
	counts := make(map[string]int)
	for _, opening := range openings {
		counts[key(opening)]++
	}
	out := make([]tally, 0, len(counts))
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		out = append(out, tally{Key: name, Count: counts[name]})
	}
	return out
}

func (c commands) weightsOf(listing skilllibrary.Listing) ([]agentWeight, error) {
	menu := make(map[string]int, len(listing.Skills))
	for _, listed := range listing.Skills {
		if !listed.Unreadable {
			menu[listed.Skill.Name()] = skills.MenuTokens(listed.Skill.Name(), listed.Description)
		}
	}
	setsOf := make(map[string][]string)
	var defaults []string
	for name, uses := range listing.Uses {
		for _, use := range uses {
			if use.Agent == "" {
				defaults = append(defaults, name)
				continue
			}
			setsOf[use.Agent] = append(setsOf[use.Agent], name)
		}
	}
	weights := []agentWeight{{Menu: menuWeight(defaults, menu, 0)}}
	for _, agent := range slices.Sorted(maps.Keys(setsOf)) {
		budget, err := c.Budgets(agent)
		if err != nil {
			return nil, c.storageFault(agent, err)
		}
		weights = append(weights, agentWeight{Agent: agent, Menu: menuWeight(setsOf[agent], menu, budget.Menu), Budget: budget.Menu})
	}
	return weights, nil
}

func menuWeight(names []string, menu map[string]int, budget int) int {
	total := 0
	for _, name := range slices.Compact(slices.Sorted(slices.Values(names))) {
		total += menu[name]
	}
	if budget > 0 {
		return min(total, budget)
	}
	return total
}

func (c commands) usageText(lang i18n.Language, report usageReport) string {
	var lines []string
	for _, weight := range report.Weights {
		lines = append(lines, c.weightText(lang, weight))
	}
	if len(report.Skills) == 0 {
		lines = append(lines, c.escapedText(lang, clitext.HostSkillUsageNone, nil))
	}
	for _, row := range report.Skills {
		lines = append(lines, c.rowText(lang, row, report.Days))
		lines = append(lines, c.tallyLines(lang, clitext.HostSkillUsageAgent, row.Agents, clitext.HostSkillUsageNoAgent)...)
		lines = append(lines, c.tallyLines(lang, clitext.HostSkillUsageSession, row.Sessions, "")...)
		lines = append(lines, c.tallyLines(lang, clitext.HostSkillUsageProject, row.Projects, clitext.HostSkillUsageNoProject)...)
	}
	return strings.Join(lines, "\n")
}

func (c commands) rowText(lang i18n.Language, row usageRow, days int) string {
	last := c.escapedText(lang, clitext.HostSkillUsageNever, nil)
	if !row.Last.IsZero() {
		last = row.Last.Format(timeLayout)
	}
	return c.escapedText(lang, clitext.HostSkillUsageRow, clitext.Params{
		clitext.ParamName:  row.Name,
		clitext.ParamMenu:  row.Menu,
		clitext.ParamOpen:  row.Open,
		clitext.ParamCount: row.Openings,
		clitext.ParamDays:  days,
		clitext.ParamWhen:  last,
	})
}

func (c commands) weightText(lang i18n.Language, weight agentWeight) string {
	if weight.Agent == "" {
		return c.escapedText(lang, clitext.HostSkillUsageWeightDefault, clitext.Params{clitext.ParamMenu: weight.Menu})
	}
	if weight.Budget > 0 {
		return c.escapedText(lang, clitext.HostSkillUsageWeightCapped, clitext.Params{
			clitext.ParamAgent: weight.Agent,
			clitext.ParamMenu:  weight.Menu,
			clitext.ParamLimit: weight.Budget,
		})
	}
	return c.escapedText(lang, clitext.HostSkillUsageWeightAgent, clitext.Params{
		clitext.ParamAgent: weight.Agent,
		clitext.ParamMenu:  weight.Menu,
	})
}

func (c commands) tallyLines(lang i18n.Language, key clitext.Key, tallies []tally, emptyKey clitext.Key) []string {
	lines := make([]string, 0, len(tallies))
	for _, item := range tallies {
		label := item.Key
		if label == "" && emptyKey != "" {
			label = c.escapedText(lang, emptyKey, nil)
		}
		lines = append(lines, "  "+c.escapedText(lang, key, clitext.Params{
			clitext.ParamName:  label,
			clitext.ParamCount: item.Count,
		}))
	}
	return lines
}
