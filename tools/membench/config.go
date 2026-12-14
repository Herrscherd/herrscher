package main

import (
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher/core/language"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const (
	defaultBinary        = "herrscher"
	defaultSamples       = 10
	defaultMaxTurns      = 6
	defaultSeed          = 1
	defaultReserveTokens = 200000
	defaultReserveUSD    = 0.5
	minMaxTurns          = 3
	float64Bits          = 64
	formatMarkdown       = "md"
	formatJSON           = "json"
	settingsAll          = "all"
)

const (
	nameHerrscher      = "herrscher"
	nameModel          = "model"
	nameBudgetTokens   = "budget-tokens"
	nameBudgetUSD      = "budget-usd"
	nameReserveTokens  = "reserve-tokens"
	nameReserveUSD     = "reserve-usd"
	nameCredentials    = "credentials"
	nameKeyEnv         = "api-key-env"
	nameVaultEnv       = "vault-env"
	nameConfigEnv      = "config-env"
	nameConsolidateEnv = "consolidate-env"
	nameMemoryAgentEnv = "memory-agent-env"
	nameEnv            = "env"
	nameDataset        = "dataset"
	nameSamples        = "samples"
	nameSeed           = "seed"
	nameSettings       = "settings"
	nameMaxTurns       = "max-turns"
	nameFormat         = "format"
	nameLang           = "lang"
)

var errUsageRequested = errors.New("membench: usage requested")

type messageError struct {
	key    msgKey
	params params
	cause  error
}

func (e messageError) Error() string {
	return string(e.key)
}

func (e messageError) Unwrap() error {
	return e.cause
}

type config struct {
	binary         string
	model          string
	budget         budget
	reserve        spend
	credentials    string
	apiKeyEnv      string
	apiKey         string
	vaultEnv       string
	configEnv      string
	consolidateEnv string
	memoryAgentEnv string
	extraEnv       []string
	dataset        string
	samples        int
	seed           uint64
	settings       []setting
	maxTurns       int
	format         string
	lang           i18n.Language
}

type envList []string

func (l *envList) String() string {
	return strings.Join(*l, " ")
}

func (l *envList) Set(value string) error {
	*l = append(*l, value)
	return nil
}

type flagSpec struct {
	name string
	key  msgKey
}

func flagCatalogue() []flagSpec {
	return []flagSpec{
		{nameHerrscher, msgFlagHerrscher},
		{nameModel, msgFlagModel},
		{nameBudgetTokens, msgFlagBudgetLimit},
		{nameBudgetUSD, msgFlagBudgetUSD},
		{nameReserveTokens, msgFlagReserveLimit},
		{nameReserveUSD, msgFlagReserveUSD},
		{nameCredentials, msgFlagAuthFile},
		{nameKeyEnv, msgFlagKeyEnv},
		{nameVaultEnv, msgFlagVaultEnv},
		{nameConfigEnv, msgFlagConfigEnv},
		{nameConsolidateEnv, msgFlagConsolidateEnv},
		{nameMemoryAgentEnv, msgFlagMemoryAgentEnv},
		{nameEnv, msgFlagEnv},
		{nameDataset, msgFlagDataset},
		{nameSamples, msgFlagSamples},
		{nameSeed, msgFlagSeed},
		{nameSettings, msgFlagSettings},
		{nameMaxTurns, msgFlagMaxTurns},
		{nameFormat, msgFlagFormat},
		{nameLang, msgFlagLang},
	}
}

func parseConfig(args []string, stderr io.Writer, msgs catalogue, defaultLang i18n.Language, getenv func(string) string) (config, error) {
	var raw rawFlags
	flags := flag.NewFlagSet("membench", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	raw.bind(flags)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			if usageErr := writeUsage(stderr, msgs, defaultLang); usageErr != nil {
				return config{}, usageErr
			}
			return config{}, errUsageRequested
		}
		return config{}, messageError{key: msgErrFlagsSyntax, cause: err}
	}
	return raw.resolve(defaultLang, getenv)
}

type rawFlags struct {
	binary, model, credentials, apiKeyEnv, vaultEnv, configEnv, consolidateEnv, memoryAgentEnv, dataset, settings, format, lang string
	env                                                                                                                         envList
	budgetTokens                                                                                                                int64
	budgetUSD                                                                                                                   float64
	reserveTokens                                                                                                               int64
	reserveUSD                                                                                                                  float64
	samples, maxTurns                                                                                                           int
	seed                                                                                                                        uint64
}

func (r *rawFlags) bind(flags *flag.FlagSet) {
	flags.StringVar(&r.binary, nameHerrscher, defaultBinary, "")
	flags.StringVar(&r.model, nameModel, "", "")
	flags.StringVar(&r.vaultEnv, nameVaultEnv, "", "")
	flags.StringVar(&r.configEnv, nameConfigEnv, "", "")
	flags.StringVar(&r.consolidateEnv, nameConsolidateEnv, "", "")
	flags.StringVar(&r.memoryAgentEnv, nameMemoryAgentEnv, "", "")
	flags.Var(&r.env, nameEnv, "")
	flags.Int64Var(&r.budgetTokens, nameBudgetTokens, 0, "")
	flags.Float64Var(&r.budgetUSD, nameBudgetUSD, 0, "")
	flags.Int64Var(&r.reserveTokens, nameReserveTokens, defaultReserveTokens, "")
	flags.Float64Var(&r.reserveUSD, nameReserveUSD, defaultReserveUSD, "")
	flags.StringVar(&r.credentials, nameCredentials, "", "")
	flags.StringVar(&r.apiKeyEnv, nameKeyEnv, "", "")
	flags.StringVar(&r.dataset, nameDataset, "", "")
	flags.IntVar(&r.samples, nameSamples, defaultSamples, "")
	flags.Uint64Var(&r.seed, nameSeed, defaultSeed, "")
	flags.StringVar(&r.settings, nameSettings, settingsAll, "")
	flags.IntVar(&r.maxTurns, nameMaxTurns, defaultMaxTurns, "")
	flags.StringVar(&r.format, nameFormat, formatMarkdown, "")
	flags.StringVar(&r.lang, nameLang, "", "")
}

func (r *rawFlags) resolve(defaultLang i18n.Language, getenv func(string) string) (config, error) {
	lang := defaultLang
	if r.lang != "" {
		parsed, err := language.FromLocale(r.lang)
		if err != nil {
			return config{}, flagError(nameLang, r.lang)
		}
		lang = parsed
	}
	cfg := config{
		model:          r.model,
		budget:         budget{tokens: r.budgetTokens, usd: r.budgetUSD},
		reserve:        spend{tokens: r.reserveTokens, usd: r.reserveUSD},
		credentials:    r.credentials,
		apiKeyEnv:      r.apiKeyEnv,
		vaultEnv:       r.vaultEnv,
		configEnv:      r.configEnv,
		consolidateEnv: r.consolidateEnv,
		memoryAgentEnv: r.memoryAgentEnv,
		extraEnv:       slices.Clone(r.env),
		dataset:        r.dataset,
		samples:        r.samples,
		seed:           r.seed,
		maxTurns:       r.maxTurns,
		format:         r.format,
		lang:           lang,
	}
	if err := r.validate(&cfg); err != nil {
		return config{}, err
	}
	if err := cfg.readAPIKey(r.apiKeyEnv, getenv); err != nil {
		return config{}, err
	}
	binary, err := exec.LookPath(r.binary)
	if err != nil {
		return config{}, herrscherError(r.binary, err)
	}
	absolute, err := filepath.Abs(binary)
	if err != nil {
		return config{}, herrscherError(r.binary, err)
	}
	cfg.binary = absolute
	return cfg, nil
}

func (c *config) readAPIKey(name string, getenv func(string) string) error {
	if name == "" {
		return nil
	}
	value := getenv(name)
	if value == "" {
		return flagError(nameKeyEnv, name)
	}
	c.apiKey = value
	return nil
}

func (r *rawFlags) validate(cfg *config) error {
	if cfg.budget.tokens < 0 {
		return flagError(nameBudgetTokens, strconv.FormatInt(cfg.budget.tokens, 10))
	}
	if cfg.budget.usd < 0 {
		return flagError(nameBudgetUSD, strconv.FormatFloat(cfg.budget.usd, 'f', -1, float64Bits))
	}
	if cfg.budget.tokens == 0 && cfg.budget.usd == 0 {
		return messageError{key: msgErrBudgetMissing}
	}
	if err := cfg.validateReserve(); err != nil {
		return err
	}
	if cfg.maxTurns < minMaxTurns {
		return flagError(nameMaxTurns, strconv.Itoa(cfg.maxTurns))
	}
	if cfg.samples < 0 {
		return flagError(nameSamples, strconv.Itoa(cfg.samples))
	}
	if cfg.format != formatMarkdown && cfg.format != formatJSON {
		return flagError(nameFormat, cfg.format)
	}
	if err := cfg.validateNamedEnv(); err != nil {
		return err
	}
	if err := cfg.validateCredentials(); err != nil {
		return err
	}
	settings, err := selectSettings(r.settings)
	if err != nil {
		return err
	}
	cfg.settings = settings
	return nil
}

func (c *config) validateNamedEnv() error {
	if c.model == "" {
		return missingFlagError(nameModel)
	}
	if c.vaultEnv == "" {
		return missingFlagError(nameVaultEnv)
	}
	if c.consolidateEnv == "" {
		return missingFlagError(nameConsolidateEnv)
	}
	if c.memoryAgentEnv == "" {
		return missingFlagError(nameMemoryAgentEnv)
	}
	if c.credentials != "" && c.configEnv == "" {
		return missingFlagError(nameConfigEnv)
	}
	for _, entry := range c.extraEnv {
		if !isAssignment(entry) {
			return flagError(nameEnv, entry)
		}
	}
	return nil
}

func (c *config) validateCredentials() error {
	if c.credentials == "" {
		return nil
	}
	if _, err := os.Stat(c.credentials); err != nil {
		return credentialsError(c.credentials, err)
	}
	return nil
}

func (c *config) validateReserve() error {
	if c.budget.tokens > 0 {
		if c.reserve.tokens <= 0 {
			return flagError(nameReserveTokens, strconv.FormatInt(c.reserve.tokens, 10))
		}
		if c.reserve.tokens > c.budget.tokens {
			return messageError{key: msgErrReserveCeiling, params: params{paramReserve: strconv.FormatInt(c.reserve.tokens, 10), paramLimit: strconv.FormatInt(c.budget.tokens, 10)}}
		}
	}
	if c.budget.usd > 0 {
		if c.reserve.usd <= 0 {
			return flagError(nameReserveUSD, strconv.FormatFloat(c.reserve.usd, 'f', -1, float64Bits))
		}
		if c.reserve.usd > c.budget.usd {
			return messageError{key: msgErrReserveCeiling, params: params{paramReserve: strconv.FormatFloat(c.reserve.usd, 'f', -1, float64Bits), paramLimit: strconv.FormatFloat(c.budget.usd, 'f', -1, float64Bits)}}
		}
	}
	return nil
}

func herrscherError(path string, cause error) error {
	if errors.Is(cause, exec.ErrNotFound) || errors.Is(cause, os.ErrNotExist) {
		return pathError(msgErrHerrscherAbsent, path, cause)
	}
	return pathError(msgErrHerrscher, path, cause)
}

func credentialsError(path string, cause error) error {
	if errors.Is(cause, os.ErrNotExist) {
		return pathError(msgErrAuthFileAbsent, path, cause)
	}
	return pathError(msgErrAuthFileRead, path, cause)
}

func flagError(name, detail string) error {
	return messageError{key: msgErrFlagValue, params: params{paramName: name, paramDetail: detail}}
}

func missingFlagError(name string) error {
	return messageError{key: msgErrFlagMissing, params: params{paramName: name}}
}

func isAssignment(entry string) bool {
	name, _, found := strings.Cut(entry, "=")
	return found && name != ""
}

func writeUsage(out io.Writer, msgs catalogue, lang i18n.Language) error {
	translator := msgs.For(lang)
	var text strings.Builder
	text.WriteString(translator.Text(msgUsage, nil) + "\n")
	for _, spec := range flagCatalogue() {
		text.WriteString("  -" + spec.name + "\n    " + translator.Text(spec.key, nil) + "\n")
	}
	if err := translator.Err(); err != nil {
		return err
	}
	_, err := io.WriteString(out, text.String())
	return err
}
