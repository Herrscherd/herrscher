package manager

import (
	"slices"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/language"
)

const nonNegativeHint = "use a non-negative integer"

type budgetCaps struct {
	cost, cohortCost     float64
	tokens, cohortTokens uint64
	costGiven            bool
}

type sessionOptions struct {
	parent, memProject, memAgent string
	projectPinned                bool
	extractor, journal           string
	consolidateEvery             int
	gateways                     []string
	caps                         budgetCaps
}

func checkParentCycle(name, parent string, all []state.Session) error {
	if parent == "" || !slices.Contains(state.TreeChain(all, parent), name) {
		return nil
	}
	return &cli.InvalidValueError{Field: "parent", Value: parent, Hint: "it would make " + name + " its own ancestor"}
}

func (h *Handler) parseSessionOptions(input contracts.Input, talks home.Place) (sessionOptions, error) {
	var options sessionOptions
	options.parent, _ = input.Lookup("parent")
	options.memProject, _ = input.Lookup("memory-project")
	if options.memProject != "" && !projects.ValidName(options.memProject) {
		return sessionOptions{}, &cli.InvalidValueError{Field: "memory-project", Value: options.memProject, Hint: "use a single name (no /, spaces, or ..)"}
	}
	options.memAgent, _ = input.Lookup("memory-agent")
	options.projectPinned = input.Bool("project-pinned")
	options.extractor, _ = input.Lookup("extractor")
	options.journal, _ = input.Lookup("journal")
	every, err := optionalNonNegative(input, "consolidate-every")
	if err != nil {
		return sessionOptions{}, err
	}
	options.consolidateEvery = every
	gwList, _ := input.Lookup("gateways")
	chatGateway := talks.ServedByChat()
	gateways, err := ParseGateways(gwList, chatGateway, h.defaultGateways)
	if err != nil {
		return sessionOptions{}, err
	}
	options.gateways = gateways
	caps, err := parseBudgetCaps(input)
	if err != nil {
		return sessionOptions{}, err
	}
	options.caps = caps
	return options, nil
}

func parseBudgetCaps(input contracts.Input) (budgetCaps, error) {
	var caps budgetCaps
	var err error
	if caps.cost, err = optionalFloat(input, "cost-cap"); err != nil {
		return budgetCaps{}, err
	}
	caps.costGiven = hasValue(input, "cost-cap")
	tokens, err := optionalNonNegative(input, "token-cap")
	if err != nil {
		return budgetCaps{}, err
	}
	caps.tokens = nonNegativeCount(tokens)
	if caps.cohortCost, err = optionalFloat(input, "cohort-cost-cap"); err != nil {
		return budgetCaps{}, err
	}
	cohortTokens, err := optionalNonNegative(input, "cohort-token-cap")
	if err != nil {
		return budgetCaps{}, err
	}
	caps.cohortTokens = nonNegativeCount(cohortTokens)
	return caps, nil
}

func hasValue(input contracts.Input, key string) bool {
	value, ok := input.Lookup(key)
	return ok && value != ""
}

func optionalFloat(input contracts.Input, key string) (float64, error) {
	value, ok := input.Lookup(key)
	if !ok || value == "" {
		return 0, nil
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, &cli.InvalidValueError{Field: key, Value: value}
	}
	return parsed, nil
}

func optionalNonNegative(input contracts.Input, key string) (int, error) {
	value, ok := input.Lookup(key)
	if !ok || value == "" {
		return 0, nil
	}
	count, err := strconv.Atoi(value)
	if err != nil || count < 0 {
		return 0, &cli.InvalidValueError{Field: key, Value: value, Hint: nonNegativeHint}
	}
	return count, nil
}

const langParam = "lang"

func parseSessionLanguage(input contracts.Input) (string, error) {
	raw, _ := input.Lookup(langParam)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	lang, err := i18n.ParseLanguage(raw)
	if err != nil {
		return "", &cli.InvalidValueError{Field: langParam, Value: raw, Hint: "use " + clitext.Choices(language.Tags()).Text(i18n.English)}
	}
	return lang.String(), nil
}

func nonNegativeCount(count int) uint64 {
	if count < 0 {
		return 0
	}
	return uint64(count)
}
