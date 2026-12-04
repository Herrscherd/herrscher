package config

import (
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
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
		{"keys with a refused provider", `{"keys": {"providers": {"anthropic": {"sources": [{"name": "a", "vault": "a-entry"}]}, "openai": {"strategy": "random", "sources": [{"name": "o", "key_cmd": ["pass", "show", "o"]}]}}}}`, "keys.providers.openai", `{"sources":[{"key_cmd":["…","…","…"],"name":"…"}],"strategy":"…"}`, FallbackUnset, func(c Config) bool {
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
		{"contextDelta.enabled not a boolean", `{"contextDelta": {"enabled": "yes"}}`, "contextDelta", "yes", FallbackOff, func(c Config) bool { return !c.ContextDeltaEnabled() }},
		{"stablePrefix.enabled not a boolean", `{"stablePrefix": {"enabled": 1}}`, "stablePrefix", "1", FallbackOff, func(c Config) bool { return !c.StablePrefixEnabled() }},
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
	if strings.Join(ignoredKeys(cfg), ",") != "approvals,skills,selfTools,telemetry,deviceAnnounce,compactAt,keys" {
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
	const file = `{"compactAt": 150, "contextLimits": {"codex": 0}, "contextDelta": {"enabled": "yes"}, "keys": {"providers": {"anthropic": {"sources": [{"name": "a", "vault": "a-entry"}]}}}}`
	cases := []struct {
		name    string
		edit    func(*Document) error
		refused string
	}{
		{"another key", func(d *Document) error { return d.Set("cmd", "claude") }, ""},
		{"the bad key fixed", func(d *Document) error { return d.Set("compactAt", "70") }, ""},
		{"a sibling entry", func(d *Document) error { return d.Set("contextLimits.claude", "5") }, ""},
		{"the bad key kept bad", func(d *Document) error { return d.Set("compactAt", "250") }, compactAtKey},
		{"the bad entry", func(d *Document) error { return d.Set("contextLimits.codex", "-1") }, "contextLimits.codex"},
		{"the section of the bad entry", func(d *Document) error { return d.Set("contextLimits", `{"codex": 0}`) }, "contextLimits.codex"},
		{"a switch set to a word", func(d *Document) error { return d.Set(ContextDeltaKey, "maybe") }, "contextDelta"},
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

func TestConfigSetOfAKeyInAnotherCaseNamesTheSpellingTheDaemonReads(t *testing.T) {
	for _, file := range []string{`{"compactAt": 70}`, `{"compactAt": 150}`} {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, value := range []string{"50", `"fifty"`} {
			err := editAndWrite(t, path, func(d *Document) error { return d.Set("CompactAt", value) })
			if !errors.Is(err, ErrUnknownKey) || !strings.Contains(err.Error(), `the daemon reads "compactAt"`) {
				t.Fatalf("%s, CompactAt %s: Write = %v, want the spelling the daemon reads", file, value, err)
			}
		}
	}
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

func TestAWronglyTypedEntryDropsOnlyThatEntry(t *testing.T) {
	limits := loadBody(t, `{"contextLimits": {"anthropic": 200000, "openai": "big"}}`)
	if len(limits.ContextLimits) != 1 || limits.ContextLimits["anthropic"] != 200000 || strings.Join(ignoredKeys(limits), ",") != "contextLimits.openai" {
		t.Fatalf("limits %v, ignored %v, want only openai dropped", limits.ContextLimits, ignoredKeys(limits))
	}
	keys := loadBody(t, `{"keys": {"providers": {"anthropic": {"sources": [{"name": "a", "vault": "a-entry"}]}, "openai": {"statuses": "429", "sources": [{"name": "o", "vault": "o-entry"}]}}}}`)
	if _, anthropic := keys.Keys.Providers[ProviderAnthropic]; !anthropic || len(keys.Keys.Providers) != 1 || !keys.Keys.ProxyEnabled() || strings.Join(ignoredKeys(keys), ",") != "keys.providers.openai" {
		t.Fatalf("keys %+v, ignored %v, want only openai dropped and the proxy on", keys.Keys, ignoredKeys(keys))
	}
	triggers := loadBody(t, `{"issueTriggers": {"github.com/a/b": {"labels": ["ready"]}, "github.com/a/c": {"labels": "ready"}}}`)
	if _, kept := triggers.IssueTriggers["github.com/a/b"]; !kept || len(triggers.IssueTriggers) != 1 || strings.Join(ignoredKeys(triggers), ",") != "issueTriggers.github.com/a/c" {
		t.Fatalf("triggers %v, ignored %v, want only github.com/a/c dropped", triggers.IssueTriggers, ignoredKeys(triggers))
	}
}

func TestAWronglyTypedValueOutsideTheEntriesDropsTheWholeSectionUnderItsName(t *testing.T) {
	cfg := loadBody(t, `{"keys": {"proxy": "yes", "providers": {"anthropic": {"sources": [{"name": "a", "vault": "a-entry"}]}}}}`)
	if cfg.Keys != nil || strings.Join(ignoredKeys(cfg), ",") != "keys" {
		t.Fatalf("keys %+v, ignored %v, want the whole section dropped and named keys", cfg.Keys, ignoredKeys(cfg))
	}
}

func TestConfigSetOfAGoodEntryBesideAWronglyTypedOneIsReadBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"contextLimits": {"anthropic": 200000, "openai": "big"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := editAndWrite(t, path, func(d *Document) error { return d.Set("contextLimits.anthropic", "300000") }); err != nil {
		t.Fatalf("Write = %v, want the good entry written", err)
	}
	cfg, err := Load(path)
	if err != nil || cfg.ContextLimits["anthropic"] != 300000 {
		t.Fatalf("Load = %v, %v, want anthropic read as 300000", cfg.ContextLimits, err)
	}
}

func TestNoValueUnderKeysShowsAStringItHolds(t *testing.T) {
	cases := map[string]struct {
		body   string
		secret string
	}{
		"key_cmd as a string":                  {`{"keys": {"providers": {"anthropic": {"sources": [{"name": "a", "key_cmd": "vault read -field=token secret/anthropic"}]}}}}`, "vault"},
		"a wrongly typed key_cmd item":         {`{"keys": {"providers": {"anthropic": {"sources": [{"name": "a", "key_cmd": ["vault", "read", 7, "secret/anthropic"]}]}}}}`, "secret/anthropic"},
		"a base URL with userinfo":             {`{"keys": {"providers": {"anthropic": {"baseURL": "ftp://user:hunter2@x.example", "sources": [{"name": "a", "vault": "a-entry"}]}}}}`, "hunter2"},
		"a base URL with a token in its query": {`{"keys": {"providers": {"anthropic": {"baseURL": "ftp://h.example/p?api_key=sk-SECRET", "sources": [{"name": "a", "vault": "a-entry"}]}}}}`, "sk-SECRET"},
		"a base URL with a token in its path":  {`{"keys": {"providers": {"anthropic": {"baseURL": "ftp://h.example/sk-PATHSECRET/v1", "sources": [{"name": "a", "vault": "a-entry"}]}}}}`, "sk-PATHSECRET"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := loadBody(t, tc.body)
			if len(cfg.Ignored) != 1 {
				t.Fatalf("ignored = %+v, want one entry", cfg.Ignored)
			}
			shown := RefusedValueError{Value: cfg.Ignored[0]}.Error()
			if strings.Contains(shown, tc.secret) || strings.Contains(shown, "user") {
				t.Fatalf("refusal %q shows %q", shown, tc.secret)
			}
		})
	}
}

func TestAWronglyTypedArrayItemIsShownByItsIndex(t *testing.T) {
	cfg := loadBody(t, `{"compactStack": ["backend", 7]}`)
	if len(cfg.Ignored) != 1 || cfg.Ignored[0].Key != compactStackKey || cfg.Ignored[0].Value != "7" {
		t.Fatalf("ignored = %+v, want compactStack with the value 7", cfg.Ignored)
	}
}

func TestAWrongTypeIsNamedInJSONWords(t *testing.T) {
	cases := map[string]string{
		`{"approvals": 5}`: "approvals holds number where the daemon reads object",
		`{"keys": {"providers": {"openai": {"statuses": "429", "sources": [{"name": "o", "vault": "o-entry"}]}}}}`: "keys.providers.openai.statuses holds string where the daemon reads array",
		`{"contextDelta": {"enabled": "yes"}}`: "contextDelta.enabled holds string where the daemon reads boolean",
	}
	for body, want := range cases {
		cfg := loadBody(t, body)
		if len(cfg.Ignored) != 1 || !strings.Contains(cfg.Ignored[0].Reason.Error(), want) {
			t.Fatalf("%s: ignored = %+v, want a reason saying %q", body, cfg.Ignored, want)
		}
	}
}

func TestEveryOccurrenceOfASectionIsMergedAsTheStandardDecoderDid(t *testing.T) {
	approvals := loadBody(t, `{"approvals": {"pluginWrites": "ask"}, "approvals": {}}`)
	if approvals.PluginWrites() != "ask" || len(approvals.Ignored) != 0 {
		t.Fatalf("plugin writes %q, ignored %+v, want ask as the base read", approvals.PluginWrites(), approvals.Ignored)
	}
	skills := loadBody(t, `{"skills": {"enabled": false}, "skills": {"roots": ["/x"]}}`)
	if skills.Skills == nil || skills.Skills.Enabled == nil || *skills.Skills.Enabled || len(skills.Skills.Roots) != 1 {
		t.Fatalf("skills %+v, want off with the roots, as the base read", skills.Skills)
	}
	if selfTools := loadBody(t, `{"selfTools": {"enabled": false}, "selfTools": {"expose": "all"}}`); !selfTools.SelfToolsOff() || selfTools.SelfToolsExpose() != "all" {
		t.Fatalf("self tools %+v, want off and all, as the base read", selfTools.SelfTools)
	}
	if telemetry := loadBody(t, `{"telemetry": {"enabled": false}, "Telemetry": {}}`); !telemetry.TelemetryOff() {
		t.Fatalf("telemetry %+v, want off, as the base read", telemetry.Telemetry)
	}
	const provider = `{"anthropic": {"sources": [{"name": "a", "vault": "a-entry"}]}}`
	if keys := loadBody(t, `{"keys": {"proxy": false, "providers": `+provider+`}, "keys": {"providers": `+provider+`}}`); keys.Keys.ProxyEnabled() || len(keys.Ignored) != 0 {
		t.Fatalf("keys %+v, ignored %+v, want the proxy off, as the base read", keys.Keys, keys.Ignored)
	}
	if cmd := loadBody(t, `{"compactAt": 70, "cmd": "a", "cmd": "b"}`); cmd.Cmd != "b" || cmd.CompactAt == nil || *cmd.CompactAt != 70 || len(cmd.Ignored) != 0 {
		t.Fatalf("config %+v, want cmd b and compactAt 70, as the base read", cmd)
	}
	stale := loadBody(t, `{"compactAt": 70, "CompactAt": 150}`)
	if stale.CompactAt != nil || strings.Join(ignoredKeys(stale), ",") != "compactAt" {
		t.Fatalf("compactAt %v, ignored %v, want the merged 150 refused", stale.CompactAt, ignoredKeys(stale))
	}
}

func TestAWronglyTypedOccurrenceSendsTheWholeSectionToItsSafeSide(t *testing.T) {
	approvals := loadBody(t, `{"approvals": 5, "approvals": {"pluginWrites": "allow"}}`)
	if approvals.PluginWrites() != "ask" || len(approvals.Ignored) != 1 || approvals.Ignored[0].Fallback != FallbackAsk {
		t.Fatalf("plugin writes %q, ignored %+v, want ask applied and said", approvals.PluginWrites(), approvals.Ignored)
	}
	skills := loadBody(t, `{"skills": "x", "Skills": {"enabled": true}}`)
	if skills.Skills == nil || skills.Skills.Enabled == nil || *skills.Skills.Enabled || len(skills.Ignored) != 1 || skills.Ignored[0].Fallback != FallbackOff {
		t.Fatalf("skills %+v, ignored %+v, want off applied and said", skills.Skills, skills.Ignored)
	}
	compactAt := loadBody(t, `{"compactAt": "x", "compactAt": 70}`)
	if compactAt.CompactAt != nil || len(compactAt.Ignored) != 1 || compactAt.Ignored[0].Fallback != FallbackUnset {
		t.Fatalf("compactAt %v, ignored %+v, want unset applied and said", compactAt.CompactAt, compactAt.Ignored)
	}
}

func TestADuplicatedEntryIsReadOnceFromItsLastValue(t *testing.T) {
	limits := loadBody(t, `{"contextLimits": {"openai": "big", "openai": 5, "claude": 3}}`)
	if limits.ContextLimits["openai"] != 5 || limits.ContextLimits["claude"] != 3 || len(limits.Ignored) != 0 {
		t.Fatalf("limits %v, ignored %+v, want the last openai and claude kept", limits.ContextLimits, limits.Ignored)
	}
	triggers := loadBody(t, `{"issueTriggers": {"github.com/a/b": {"labels": "x"}, "github.com/a/b": {"labels": ["ready"]}, "github.com/a/c": {"labels": ["ready"]}}}`)
	if len(triggers.IssueTriggers) != 2 || len(triggers.Ignored) != 0 {
		t.Fatalf("triggers %v, ignored %+v, want both repositories kept", triggers.IssueTriggers, triggers.Ignored)
	}
}

func TestAnEntryWrittenAgainInALaterOccurrenceTakesItsLastValue(t *testing.T) {
	cfg := loadBody(t, `{"contextLimits": {"openai": "big", "claude": 3}, "contextLimits": {"openai": 5}}`)
	if cfg.ContextLimits["openai"] != 5 || cfg.ContextLimits["claude"] != 3 || len(cfg.Ignored) != 0 {
		t.Fatalf("limits %v, ignored %+v, want openai 5 and claude kept without a warning", cfg.ContextLimits, cfg.Ignored)
	}
}

func TestAWronglyTypedFieldBesideTheEntriesSendsTheSectionToItsSafeSide(t *testing.T) {
	const providers = `"providers": {"anthropic": {"sources": [{"name": "a", "vault": "a-entry"}]}}`
	for _, body := range []string{
		`{"keys": {"proxy": "x", ` + providers + `}, "keys": {"proxy": true}}`,
		`{"keys": {"proxy": "x", "proxy": true, ` + providers + `}}`,
		`{"keys": {"proxy": "x", "Proxy": true, ` + providers + `}}`,
	} {
		cfg := loadBody(t, body)
		if cfg.Keys.ProxyEnabled() || strings.Join(ignoredKeys(cfg), ",") != "keys" {
			t.Fatalf("%s: keys %+v, ignored %v, want the proxy off and keys named", body, cfg.Keys, ignoredKeys(cfg))
		}
	}
}

func TestConfigSetRefusesAStructFieldWrittenTwiceInAnotherCase(t *testing.T) {
	for _, file := range []string{
		`{"skills": {"enabled": true, "Enabled": false}}`,
		`{"keys": {"providers": {"anthropic": {"strategy": "failover", "Strategy": "round_robin", "sources": [{"name": "a", "vault": "a-entry"}]}}}}`,
		`{"keys": {"providers": {"anthropic": {"sources": [{"name": "a", "Name": "b", "vault": "a-entry"}]}}}}`,
	} {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := editAndWrite(t, path, func(d *Document) error { return d.Set("cmd", "claude") }); !errors.Is(err, ErrDuplicateKey) {
			t.Fatalf("%s: Write = %v, want ErrDuplicateKey", file, err)
		}
	}
}

func TestConfigSetKeepsExactNamesInsideTheEntryMaps(t *testing.T) {
	for _, file := range []string{
		`{"contextLimits": {"Codex": 1, "codex": 2}}`,
		`{"issueTriggers": {"github.com/a/B": {"labels": ["x"]}, "github.com/a/b": {"labels": ["x"]}}}`,
		`{"keys": {"providers": {"anthropic": {"sources": [{"name": "a", "vault": "a-entry"}]}, "Anthropic": {"sources": [{"name": "b", "vault": "b-entry"}]}}}}`,
	} {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := editAndWrite(t, path, func(d *Document) error { return d.Set("cmd", "claude") }); errors.Is(err, ErrDuplicateKey) {
			t.Fatalf("%s: Write = %v, want the entries in two cases accepted as distinct names", file, err)
		}
	}
}

func TestConfigSetRefusesAFileThatWritesAKeyTwice(t *testing.T) {
	for _, file := range []string{`{"approvals": {"pluginWrites": "ask"}, "approvals": {}}`, `{"telemetry": {"enabled": false}, "Telemetry": {}}`, `{"contextLimits": {"codex": 1, "codex": 2}}`} {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := editAndWrite(t, path, func(d *Document) error { return d.Set("cmd", "claude") }); !errors.Is(err, ErrDuplicateKey) {
			t.Fatalf("%s: Write = %v, want ErrDuplicateKey", file, err)
		}
		doc, err := ReadDocument(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.Get(""); err != nil {
			t.Fatalf("%s: Get = %v, want config get to keep working", file, err)
		}
	}
}

func TestEverySpellingOfTheEntriesKeyIsMergedDeterministically(t *testing.T) {
	const body = `{"keys": {"providers": {"openai": {"strategy": 5, "sources": [{"name": "o", "vault": "o-entry"}]}}, "Providers": {"anthropic": {"sources": [{"name": "a", "vault": "a-entry"}]}}}}`
	for range 50 {
		cfg := loadBody(t, body)
		if cfg.Keys == nil || len(cfg.Keys.Providers) != 1 || strings.Join(ignoredKeys(cfg), ",") != "keys.providers.openai" {
			t.Fatalf("keys %+v, ignored %+v, want both spellings of providers merged, openai refused and anthropic kept", cfg.Keys, cfg.Ignored)
		}
		if _, anthropic := cfg.Keys.Providers[ProviderAnthropic]; !anthropic {
			t.Fatalf("providers %v, want anthropic", cfg.Keys.Providers)
		}
	}
}

func TestEverySpellingOfAVendorIsDroppedEvenOneOfTheWrongType(t *testing.T) {
	cfg := loadBody(t, `{"contextLimits": {"Claude": "x", "claude": 5, "codex": 4}}`)
	if len(cfg.ContextLimits) != 1 || cfg.ContextLimits["codex"] != 4 || strings.Join(ignoredKeys(cfg), ",") != "contextLimits.Claude,contextLimits.claude" {
		t.Fatalf("limits %v, ignored %v, want both claude spellings dropped", cfg.ContextLimits, ignoredKeys(cfg))
	}
}

func TestADottedEntryNameIsShownWhole(t *testing.T) {
	triggers := loadBody(t, `{"issueTriggers": {"github.com/a/b.c": {"labels": "ready"}}}`)
	if len(triggers.Ignored) != 1 || triggers.Ignored[0].Key != "issueTriggers.github.com/a/b.c" || triggers.Ignored[0].Value != "ready" || !strings.Contains(triggers.Ignored[0].Reason.Error(), "issueTriggers.github.com/a/b.c.labels holds string") {
		t.Fatalf("ignored = %+v, want the dotted repository, its labels value and an unescaped field", triggers.Ignored)
	}
	limits := loadBody(t, `{"contextLimits": {"vendor.v2": "big"}}`)
	if len(limits.Ignored) != 1 || limits.Ignored[0].Key != "contextLimits.vendor.v2" || limits.Ignored[0].Value != "big" {
		t.Fatalf("ignored = %+v, want the dotted vendor and its value", limits.Ignored)
	}
}

func TestEveryConfigFieldHasASection(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "config.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	tags := configTags(t, file)
	known := make(map[string]bool)
	for _, entry := range sections() {
		known[entry.name] = true
	}
	for _, tag := range tags {
		if !known[tag] {
			t.Errorf("Config field %q has no entry in sections()", tag)
		}
		delete(known, tag)
	}
	for name := range known {
		t.Errorf("sections() lists %q, which no Config field reads", name)
	}
}

func configTags(t *testing.T, file *ast.File) []string {
	t.Helper()
	var tags []string
	ast.Inspect(file, func(node ast.Node) bool {
		spec, isType := node.(*ast.TypeSpec)
		if !isType || spec.Name.Name != "Config" {
			return true
		}
		structType, isStruct := spec.Type.(*ast.StructType)
		if !isStruct {
			t.Fatal("Config is not a struct")
		}
		for _, field := range structType.Fields.List {
			if field.Tag == nil {
				continue
			}
			name, _, _ := strings.Cut(strings.Trim(structTag(field.Tag.Value, "json"), `"`), ",")
			if name != "" && name != "-" {
				tags = append(tags, name)
			}
		}
		return false
	})
	return tags
}

func structTag(literal, key string) string {
	unquoted, err := strconv.Unquote(literal)
	if err != nil {
		return ""
	}
	for field := range strings.FieldsSeq(unquoted) {
		if value, found := strings.CutPrefix(field, key+":"); found {
			return value
		}
	}
	return ""
}
