package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadBody(t *testing.T, body string) Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load(%s): %v", body, err)
	}
	return cfg
}

func ignoredKeys(cfg Config) []string {
	keys := make([]string, 0, len(cfg.Ignored))
	for _, ignored := range cfg.Ignored {
		keys = append(keys, ignored.Key)
	}
	return keys
}

func TestEachRefusedValueIsReadAsTheSideThatGrantsLess(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		key      string
		value    string
		fallback Fallback
		read     func(Config) bool
	}{
		{"compactAt out of range", `{"compactAt": 150}`, compactAtKey, "150", FallbackUnset, func(c Config) bool { return c.CompactAt == nil }},
		{"compactStack listing a stage twice", `{"compactStack": ["backend", "backend"]}`, compactStackKey, `["backend","backend"]`, FallbackUnset, func(c Config) bool { return c.CompactStack == nil }},
		{"contextLimits with a zero size", `{"contextLimits": {"codex": 0, "claude": 5}}`, "contextLimits.codex", "0", FallbackUnset, func(c Config) bool { return len(c.ContextLimits) == 1 && c.ContextLimits["claude"] == 5 }},
		{"keys with a refused provider", `{"keys": {"providers": {"anthropic": {"sources": [{"name": "a", "key_env": "A"}]}, "openai": {"strategy": "random", "sources": [{"name": "o", "key_cmd": ["pass", "show", "o"]}]}}}}`, "keys.providers.openai", `{"strategy":"random","sources":[{"name":"o","key_cmd":["pass"]}]}`, FallbackUnset, func(c Config) bool {
			_, openai := c.Keys.Providers[ProviderOpenAI]
			_, anthropic := c.Keys.Providers[ProviderAnthropic]
			return anthropic && !openai && c.Keys.ProxyEnabled()
		}},
		{"deviceListen without a usable port", `{"deviceListen": "host:0", "deviceTailscale": {"port": 8443}}`, deviceListenKey, "host:0", FallbackOff, func(c Config) bool { return c.DeviceListen == "" && c.DeviceTailscale.Port == 8443 }},
		{"deviceTailscale port out of range", `{"deviceTailscale": {"port": 70000}}`, deviceTailscalePortKey, "70000", FallbackOff, func(c Config) bool { return c.DeviceTailscale.Port == 0 }},
		{"outboundFileMaxMB out of range", `{"outboundFileMaxMB": 2048}`, outboundFileMaxMBKey, "2048", FallbackUnset, func(c Config) bool { return c.OutboundFileMaxMB == 0 }},
		{"issueTriggers with a refused trigger", `{"issueTriggers": {"github.com/a/b": {"labels": ["ready"]}, "github.com/a/c": {}}}`, "issueTriggers.github.com/a/c", "{}", FallbackUnset, func(c Config) bool {
			_, kept := c.IssueTriggers["github.com/a/b"]
			return kept && len(c.IssueTriggers) == 1
		}},
		{"approvals.pluginWrites typo", `{"approvals": {"pluginWrites": "alow"}}`, PluginWritesKey, "alow", FallbackAsk, func(c Config) bool { return c.PluginWrites() == "ask" }},
		{"contextDelta.enabled not a boolean", `{"contextDelta": {"enabled": "yes"}}`, ContextDeltaKey, "yes", FallbackOff, func(c Config) bool { return !c.ContextDeltaEnabled() }},
		{"stablePrefix.enabled not a boolean", `{"stablePrefix": {"enabled": 1}}`, StablePrefixKey, "1", FallbackOff, func(c Config) bool { return !c.StablePrefixEnabled() }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := loadBody(t, tc.body)
			if len(cfg.Ignored) != 1 {
				t.Fatalf("ignored = %+v, want one entry for %s", cfg.Ignored, tc.key)
			}
			got := cfg.Ignored[0]
			if got.Key != tc.key || got.Value != tc.value || got.Fallback != tc.fallback || got.Reason == nil {
				t.Fatalf("ignored = %+v, want key %s, value %s, fallback %v and a reason", got, tc.key, tc.value, tc.fallback)
			}
			if !tc.read(cfg) {
				t.Fatalf("config %+v does not read the fallback", cfg)
			}
		})
	}
}

func TestEverySpellingOfAContextLimitVendorListedTwiceIsDropped(t *testing.T) {
	cfg := loadBody(t, `{"contextLimits": {"codex": 1, "Codex": 2, "claude": 3}}`)
	if strings.Join(ignoredKeys(cfg), ",") != "contextLimits.Codex,contextLimits.codex" || len(cfg.ContextLimits) != 1 || cfg.ContextLimits["claude"] != 3 {
		t.Fatalf("ignored %v, limits %v, want both codex spellings dropped and claude kept", ignoredKeys(cfg), cfg.ContextLimits)
	}
}

func TestAWronglyTypedKeyFallsBackWithoutSinkingTheOthers(t *testing.T) {
	cfg := loadBody(t, `{
  "cmd": "claude --effort low",
  "approvals": "allow",
  "skills": {"enabled": "no"},
  "selfTools": 1,
  "telemetry": "on",
  "deviceAnnounce": "yes",
  "compactAt": "70",
  "keys": {"proxy": "yes", "providers": {}},
  "workspace": "/work"
}`)
	if cfg.Cmd != "claude --effort low" || cfg.Workspace != "/work" {
		t.Fatalf("cmd %q, workspace %q, want the well typed keys read", cfg.Cmd, cfg.Workspace)
	}
	if cfg.PluginWrites() != "ask" || !cfg.SelfToolsOff() || !cfg.TelemetryOff() || cfg.DeviceAnnounceEnabled() || cfg.CompactAt != nil || cfg.Keys != nil {
		t.Fatalf("config %+v, want plugin writes ask, self tools, telemetry and announce off, compactAt and keys unset", cfg)
	}
	if cfg.Skills == nil || cfg.Skills.Enabled == nil || *cfg.Skills.Enabled {
		t.Fatalf("skills = %+v, want off", cfg.Skills)
	}
	if strings.Join(ignoredKeys(cfg), ",") != "approvals,skills.enabled,selfTools,telemetry,deviceAnnounce,compactAt,keys.proxy" {
		t.Fatalf("ignored keys = %v, want each wrongly typed key in file order", ignoredKeys(cfg))
	}
	for _, ignored := range cfg.Ignored {
		if !errors.Is(ignored.Reason, ErrWrongType) {
			t.Fatalf("ignored %+v, want ErrWrongType", ignored)
		}
	}
	if cfg.Ignored[0].Value != "allow" || cfg.Ignored[1].Value != "no" {
		t.Fatalf("values %q and %q, want the values as written", cfg.Ignored[0].Value, cfg.Ignored[1].Value)
	}
}

func TestLoadStillRefusesWhatItCannotReadSafely(t *testing.T) {
	cases := map[string]struct {
		body string
		want func(error) bool
	}{
		"a syntax error":                    {`{"compactAt": 70,`, func(err error) bool { _, syntax := errors.AsType[*json.SyntaxError](err); return syntax }},
		"a top level that is not an object": {`["compactAt"]`, func(err error) bool { return errors.Is(err, ErrNotADocument) }},
		"a wrongly typed instance":          {`{"instance": 5}`, func(err error) bool { return errors.Is(err, ErrWrongType) && strings.Contains(err.Error(), "instance") }},
		"a wrongly typed owner":             {`{"owner": ["me"]}`, func(err error) bool { return errors.Is(err, ErrWrongType) && strings.Contains(err.Error(), "owner") }},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path); !tc.want(err) {
				t.Fatalf("Load(%s) = %v, want it refused", tc.body, err)
			}
		})
	}
}

func TestAnIgnoredValueNamesTheKeyTheQuotedValueAndTheReason(t *testing.T) {
	refused := RefusedValueError{Value: loadBody(t, `{"compactStack": ["backend", "backend"]}`).Ignored[0]}
	if got := refused.Error(); !strings.HasPrefix(got, `compactStack "[\"backend\",\"backend\"]": `) || !errors.Is(refused, errDuplicateStage) {
		t.Fatalf("Error() = %q, want the key, the quoted value and errDuplicateStage", got)
	}
	long := IgnoredValue{Key: "cmd", Value: strings.Repeat("x", 500)}
	if shown := long.Shown(); len(shown) > shownLimit+8 || !strings.HasSuffix(shown, `…"`) {
		t.Fatalf("Shown() = %q, want a capped value", shown)
	}
}

func TestConfigSetRefusesABadValueOnlyUnderTheEditedKey(t *testing.T) {
	const file = `{"compactAt": 150, "contextLimits": {"codex": 0}, "contextDelta": {"enabled": "yes"}, "keys": {"providers": {"anthropic": {"sources": [{"name": "a", "key_env": "A"}]}}}}`
	cases := []struct {
		name    string
		edit    func(*Document) error
		refused string
	}{
		{"another key", func(d *Document) error { return d.Set("cmd", "claude") }, ""},
		{"the bad key fixed", func(d *Document) error { return d.Set("compactAt", "70") }, ""},
		{"a sibling entry", func(d *Document) error { return d.Set("contextLimits.claude", "5") }, ""},
		{"the bad key kept bad", func(d *Document) error { return d.Set("compactAt", "250") }, compactAtKey},
		{"the bad key in another case", func(d *Document) error { return d.Set("CompactAt", "250") }, compactAtKey},
		{"the bad entry", func(d *Document) error { return d.Set("contextLimits.codex", "-1") }, "contextLimits.codex"},
		{"the section of the bad entry", func(d *Document) error { return d.Set("contextLimits", `{"codex": 0}`) }, "contextLimits.codex"},
		{"a switch set to a word", func(d *Document) error { return d.Set(ContextDeltaKey, "maybe") }, ContextDeltaKey},
		{"an unset that leaves a provider without a key", func(d *Document) error { return d.Unset("keys.providers.anthropic.sources") }, "keys.providers.anthropic"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
				t.Fatal(err)
			}
			err := editAndWrite(t, path, tc.edit)
			refusal, refused := errors.AsType[RefusedValueError](err)
			if tc.refused == "" && err != nil {
				t.Fatalf("Write = %v, want the edit written beside the bad values", err)
			}
			if tc.refused != "" && (!refused || refusal.Value.Key != tc.refused) {
				t.Fatalf("Write = %v, want it refused for %s", err, tc.refused)
			}
		})
	}
}

func editAndWrite(t *testing.T, path string, edit func(*Document) error) error {
	t.Helper()
	doc, err := ReadDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	if editErr := edit(&doc); editErr != nil {
		t.Fatal(editErr)
	}
	_, err = doc.Write(path)
	return err
}

func TestConfigSetRefusesAFileTheDaemonCannotStartWith(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"instance": 5}`), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := ReadDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Set("cmd", "claude"); err != nil {
		t.Fatal(err)
	}
	if _, err := doc.Write(path); !errors.Is(err, ErrWrongType) {
		t.Fatalf("Write = %v, want the wrongly typed instance refused", err)
	}
}
