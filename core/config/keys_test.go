package config

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateKeysAcceptsVaultEntries(t *testing.T) {
	keys := &KeysConfig{Providers: map[string]ProviderKeys{
		ProviderAnthropic: {Sources: []KeySource{{Name: "main", Vault: "anthropic-main"}}},
		ProviderXAI:       {Sources: []KeySource{{Name: "main", Vault: "xai-main"}}},
		ProviderOpenAI: {
			Strategy: StrategyRoundRobin,
			Sources: []KeySource{
				{Name: "a", Vault: "openai-a"},
				{Name: "b", Vault: "openai-b"},
			},
		},
	}}
	if err := ValidateKeys(keys); err != nil {
		t.Fatalf("ValidateKeys: %v", err)
	}
}

func TestValidateKeysRejections(t *testing.T) {
	cases := map[string]struct {
		keys *KeysConfig
		want error
	}{
		"unknown provider": {
			keys: &KeysConfig{Providers: map[string]ProviderKeys{"cursor": {Sources: []KeySource{{Name: "k", Vault: "x"}}}}},
			want: ErrKeysProvider,
		},
		"no vault entry on one source": {
			keys: &KeysConfig{Providers: map[string]ProviderKeys{ProviderAnthropic: {Sources: []KeySource{{Name: "k"}}}}},
			want: ErrKeysSource,
		},
		"literal key value in config": {
			keys: &KeysConfig{Providers: map[string]ProviderKeys{ProviderAnthropic: {Sources: []KeySource{{Name: "k", Literal: "sk-live-value"}}}}},
			want: ErrKeysPlaintext,
		},
		"literal key value beside a vault entry": {
			keys: &KeysConfig{Providers: map[string]ProviderKeys{ProviderAnthropic: {Sources: []KeySource{{Name: "k", Vault: "anthropic-main", Literal: "sk-live-value"}}}}},
			want: ErrKeysPlaintext,
		},
		"retired key_env origin": {
			keys: &KeysConfig{Providers: map[string]ProviderKeys{ProviderAnthropic: {Sources: []KeySource{{Name: "k", KeyEnv: "ANTHROPIC_KEY"}}}}},
			want: ErrKeysSourceRemoved,
		},
		"retired key_file origin": {
			keys: &KeysConfig{Providers: map[string]ProviderKeys{ProviderOpenAI: {Sources: []KeySource{{Name: "k", KeyFile: "~/keys/a"}}}}},
			want: ErrKeysSourceRemoved,
		},
		"retired key_cmd origin": {
			keys: &KeysConfig{Providers: map[string]ProviderKeys{ProviderOpenAI: {Sources: []KeySource{{Name: "k", KeyCmd: []string{"pass", "show", "openai"}}}}}},
			want: ErrKeysSourceRemoved,
		},
		"duplicate key name": {
			keys: &KeysConfig{Providers: map[string]ProviderKeys{ProviderAnthropic: {Sources: []KeySource{
				{Name: "k", Vault: "a"}, {Name: "k", Vault: "b"},
			}}}},
			want: ErrKeysSourceName,
		},
		"pool without any source": {
			keys: &KeysConfig{Providers: map[string]ProviderKeys{ProviderAnthropic: {}}},
			want: ErrKeysNoSource,
		},
		"base URL without scheme": {
			keys: &KeysConfig{Providers: map[string]ProviderKeys{ProviderAnthropic: {BaseURL: "api.example.com", Sources: []KeySource{{Name: "k", Vault: "a"}}}}},
			want: ErrKeysBaseURL,
		},
		"unknown strategy": {
			keys: &KeysConfig{Providers: map[string]ProviderKeys{ProviderAnthropic: {Strategy: "random", Sources: []KeySource{{Name: "k", Vault: "a"}}}}},
			want: ErrKeysStrategy,
		},
		"status outside error range": {
			keys: &KeysConfig{Providers: map[string]ProviderKeys{ProviderAnthropic: {Statuses: []int{200}, Sources: []KeySource{{Name: "k", Vault: "a"}}}}},
			want: ErrKeysStatus,
		},
		"negative cooldown": {
			keys: &KeysConfig{Providers: map[string]ProviderKeys{ProviderAnthropic: {CooldownSeconds: -1, Sources: []KeySource{{Name: "k", Vault: "a"}}}}},
			want: ErrKeysCooldown,
		},
		"vault entry name with a path": {
			keys: &KeysConfig{Providers: map[string]ProviderKeys{ProviderAnthropic: {Sources: []KeySource{{Name: "k", Vault: "../escape"}}}}},
			want: ErrKeysVaultName,
		},
		"vault entry name too long": {
			keys: &KeysConfig{Providers: map[string]ProviderKeys{ProviderAnthropic: {Sources: []KeySource{{Name: "k", Vault: strings.Repeat("a", 65)}}}}},
			want: ErrKeysVaultName,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if err := ValidateKeys(tc.keys); !errors.Is(err, tc.want) {
				t.Fatalf("ValidateKeys = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestProxyEnabledFollowsTheSwitch(t *testing.T) {
	off := false
	withPool := map[string]ProviderKeys{ProviderAnthropic: {Sources: []KeySource{{Name: "k", Vault: "a"}}}}
	if (&KeysConfig{Providers: withPool}).ProxyEnabled() != true {
		t.Fatal("a configured pool should enable the proxy by default")
	}
	if (&KeysConfig{Providers: withPool, Proxy: &off}).ProxyEnabled() {
		t.Fatal("proxy: false should turn it off")
	}
	if (&KeysConfig{}).ProxyEnabled() {
		t.Fatal("an empty keys section should leave it off")
	}
}
