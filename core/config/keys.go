package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const (
	// StrategyFailover moves to the next key only when the current one fails.
	StrategyFailover = "failover"
	// StrategyRoundRobin rotates through the keys in turn.
	StrategyRoundRobin = "round_robin"
)

const (
	// ProviderAnthropic names the Anthropic API key pool.
	ProviderAnthropic = "anthropic"
	// ProviderOpenAI names the OpenAI API key pool.
	ProviderOpenAI = "openai"
	// ProviderXAI names the xAI API key pool, served to Grok Build.
	ProviderXAI = "xai"
)

const (
	defaultCooldownSeconds = 300
	// DefaultMaxBodyBytes is the request body cap the proxy buffers for replay.
	DefaultMaxBodyBytes = 32 << 20
)

func defaultFailoverStatuses() []int {
	return []int{401, 429, 529}
}

var (
	// ErrKeysProvider reports a provider name the proxy does not serve.
	ErrKeysProvider = errors.New("unknown key provider")
	// ErrKeysStrategy reports a strategy other than failover or round_robin.
	ErrKeysStrategy = errors.New("unknown key strategy")
	// ErrKeysStatus reports a failover status outside 400 to 599.
	ErrKeysStatus = errors.New("failover status outside 400 to 599")
	// ErrKeysSource reports a key source that names no vault entry: the vault is the only place a key comes from.
	ErrKeysSource = errors.New("a key needs a vault entry")
	// ErrKeysSourceRemoved reports a key source that still names a retired origin, such as key_env, key_file or key_cmd.
	ErrKeysSourceRemoved = errors.New("key_env, key_file and key_cmd are retired: store the key with herrscher vault set and name it with vault")
	// ErrKeysPlaintext reports a key value written in config.json, which the daemon refuses: the key lives in the vault.
	ErrKeysPlaintext = errors.New("a key value in config.json is refused: store it with herrscher vault set and name the entry with vault")
	// ErrKeysSourceName reports a key name that is empty or listed twice in one provider.
	ErrKeysSourceName = errors.New("a key name is empty or listed twice")
	// ErrKeysBaseURL reports a base URL that is not an absolute http or https URL.
	ErrKeysBaseURL = errors.New("key base URL is not an absolute http or https URL")
	// ErrKeysCooldown reports a negative cooldown or body cap.
	ErrKeysCooldown = errors.New("cooldownSeconds and maxBodyBytes must not be negative")
	// ErrKeysNoSource reports a provider with no key to send requests with.
	ErrKeysNoSource = errors.New("a provider needs at least one key source")
	// ErrKeysVaultName reports a vault entry name that is empty or longer than 64 characters, starts with a character other than a letter or digit, or holds a character outside letters, digits, dot, dash and underscore.
	ErrKeysVaultName = errors.New("vault entry name must be 1 to 64 characters, the first a letter or digit, the rest letters, digits, dot, dash or underscore")
)

var vaultNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// ValidVaultName reports whether name is an entry name the vault accepts.
func ValidVaultName(name string) bool {
	return vaultNamePattern.MatchString(name)
}

// KeysConfig is the keys section of config.json: the key pools the local proxy rotates across.
type KeysConfig struct {
	Proxy     *bool                   `json:"proxy,omitempty"`
	Providers map[string]ProviderKeys `json:"providers,omitempty"`
}

// ProviderKeys is one provider pool of keys and the rules that rotate them.
type ProviderKeys struct {
	BaseURL         string      `json:"baseURL,omitempty"`
	Strategy        string      `json:"strategy,omitempty"`
	Statuses        []int       `json:"statuses,omitempty"`
	CooldownSeconds int         `json:"cooldownSeconds,omitempty"`
	MaxBodyBytes    int64       `json:"maxBodyBytes,omitempty"`
	Sources         []KeySource `json:"sources"`
}

// KeySource says where one key is read from: the vault entry named by Vault. The legacy fields hold whatever config.json writes under them, of any JSON type, so that a legacy source is refused whatever its value.
type KeySource struct {
	Name    string          `json:"name"`
	Vault   string          `json:"vault,omitempty"`
	Literal json.RawMessage `json:"key,omitempty"`
	KeyEnv  json.RawMessage `json:"key_env,omitempty"`
	KeyFile json.RawMessage `json:"key_file,omitempty"`
	KeyCmd  json.RawMessage `json:"key_cmd,omitempty"`
}

func written(raw json.RawMessage) bool {
	return len(raw) > 0 && string(raw) != "null"
}

// LegacyKeySourceError reports a key source of config.json that still holds a key value or a retired origin: Entry is the vault entry to store the key under, Reason the sentinel it wraps.
type LegacyKeySourceError struct {
	Provider string
	Source   string
	Entry    string
	Reason   error
}

// Error names the provider, the key source and the vault entry to store the key under.
func (e LegacyKeySourceError) Error() string {
	return fmt.Sprintf("keys.providers.%s, key %q: %v", e.Provider, e.Source, e.Reason)
}

// Unwrap returns the reason, so a caller matches its sentinel.
func (e LegacyKeySourceError) Unwrap() error {
	return e.Reason
}

// ProxyEnabled reports whether the local proxy runs.
func (k *KeysConfig) ProxyEnabled() bool {
	if k == nil || len(k.Providers) == 0 {
		return false
	}
	return k.Proxy == nil || *k.Proxy
}

// ValidateKeys checks every provider and key source, wrapping the first failing sentinel.
func ValidateKeys(keys *KeysConfig) error {
	if keys == nil {
		return nil
	}
	for _, provider := range sortedProviders(keys.Providers) {
		if err := validateProvider(provider, keys.Providers[provider]); err != nil {
			if _, legacy := errors.AsType[LegacyKeySourceError](err); legacy {
				return err
			}
			return fmt.Errorf("keys.providers.%s: %w", provider, err)
		}
	}
	return nil
}

func repairKeys(cfg *Config) []IgnoredValue {
	if cfg.Keys == nil {
		return nil
	}
	var ignored []IgnoredValue
	for _, provider := range sortedProviders(cfg.Keys.Providers) {
		pool := cfg.Keys.Providers[provider]
		err := validateProvider(provider, pool)
		if err == nil || errors.Is(err, ErrKeysPlaintext) || errors.Is(err, ErrKeysSourceRemoved) {
			continue
		}
		ignored = append(ignored, IgnoredValue{Key: keysKey + ".providers." + provider, Value: maskedValue(pool), Reason: err, Fallback: FallbackUnset})
		delete(cfg.Keys.Providers, provider)
	}
	return ignored
}

func sortedProviders(providers map[string]ProviderKeys) []string {
	names := make([]string, 0, len(providers))
	for name := range providers {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func validateProvider(provider string, pool ProviderKeys) error {
	if err := validateLegacySources(provider, pool.Sources); err != nil {
		return err
	}
	if provider != ProviderAnthropic && provider != ProviderOpenAI && provider != ProviderXAI {
		return fmt.Errorf("%q: %w", provider, ErrKeysProvider)
	}
	if err := validateBaseURL(pool.BaseURL); err != nil {
		return err
	}
	if err := validateStrategy(pool.Strategy); err != nil {
		return err
	}
	if err := validateStatuses(pool.Statuses); err != nil {
		return err
	}
	if pool.CooldownSeconds < 0 || pool.MaxBodyBytes < 0 {
		return ErrKeysCooldown
	}
	if len(pool.Sources) == 0 {
		return ErrKeysNoSource
	}
	return validateSources(pool.Sources)
}

func validateLegacySources(provider string, sources []KeySource) error {
	for index := range sources {
		if err := legacySourceError(provider, sources[index]); err != nil {
			return err
		}
	}
	return nil
}

func legacySourceError(provider string, source KeySource) error {
	reason := ErrKeysSourceRemoved
	if written(source.Literal) {
		reason = ErrKeysPlaintext
	} else if !written(source.KeyEnv) && !written(source.KeyFile) && !written(source.KeyCmd) {
		return nil
	}
	entry := source.Vault
	if entry == "" {
		entry = source.Name
	}
	return LegacyKeySourceError{Provider: provider, Source: source.Name, Entry: entry, Reason: reason}
}

func validateBaseURL(raw string) error {
	if raw == "" {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ErrKeysBaseURL
	}
	return nil
}

func validateStrategy(strategy string) error {
	if strategy == "" || strategy == StrategyFailover || strategy == StrategyRoundRobin {
		return nil
	}
	return fmt.Errorf("%q: %w", strategy, ErrKeysStrategy)
}

func validateStatuses(statuses []int) error {
	for _, status := range statuses {
		if status < 400 || status > 599 {
			return fmt.Errorf("%d: %w", status, ErrKeysStatus)
		}
	}
	return nil
}

func validateSources(sources []KeySource) error {
	seen := make(map[string]bool, len(sources))
	for index := range sources {
		source := sources[index]
		if strings.TrimSpace(source.Name) == "" || seen[source.Name] {
			return fmt.Errorf("%q: %w", source.Name, ErrKeysSourceName)
		}
		seen[source.Name] = true
		if err := validateSourceVault(source); err != nil {
			return fmt.Errorf("key %q: %w", source.Name, err)
		}
	}
	return nil
}

func validateSourceVault(source KeySource) error {
	if source.Vault == "" {
		return ErrKeysSource
	}
	if !ValidVaultName(source.Vault) {
		return ErrKeysVaultName
	}
	return nil
}

// EffectiveStrategy returns the strategy of a pool, with the default applied.
func (p ProviderKeys) EffectiveStrategy() string {
	if p.Strategy == "" {
		return StrategyFailover
	}
	return p.Strategy
}

// EffectiveStatuses returns the statuses that move a request to the next key.
func (p ProviderKeys) EffectiveStatuses() []int {
	if len(p.Statuses) == 0 {
		return defaultFailoverStatuses()
	}
	return slices.Clone(p.Statuses)
}

// EffectiveCooldownSeconds returns the cooldown without a Retry-After, with the default applied.
func (p ProviderKeys) EffectiveCooldownSeconds() int {
	if p.CooldownSeconds == 0 {
		return defaultCooldownSeconds
	}
	return p.CooldownSeconds
}

// EffectiveMaxBodyBytes returns the largest request body the proxy buffers, with the default applied.
func (p ProviderKeys) EffectiveMaxBodyBytes() int64 {
	if p.MaxBodyBytes == 0 {
		return DefaultMaxBodyBytes
	}
	return p.MaxBodyBytes
}
