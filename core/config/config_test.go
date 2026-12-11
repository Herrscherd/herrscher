package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTelemetryIsOffOnlyWhenConfiguredOff(t *testing.T) {
	cases := map[string]struct {
		json string
		want bool
	}{
		"absent":   {json: `{}`, want: false},
		"no flag":  {json: `{"telemetry":{}}`, want: false},
		"enabled":  {json: `{"telemetry":{"enabled":true}}`, want: false},
		"disabled": {json: `{"telemetry":{"enabled":false}}`, want: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tc.json), 0o600); err != nil {
				t.Fatal(err)
			}
			c, err := Load(path)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got := c.TelemetryOff(); got != tc.want {
				t.Fatalf("TelemetryOff() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLoadSessionMaxIdleDays(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	if err := os.WriteFile(p, []byte(`{"sessionMaxIdleDays": 7}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.SessionMaxIdleDays != 7 {
		t.Fatalf("SessionMaxIdleDays = %d, want 7", c.SessionMaxIdleDays)
	}
}

func TestLoadSkillsConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"skills":{"enabled":false,"roots":["/opt/skills"]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Skills == nil || c.Skills.Enabled == nil || *c.Skills.Enabled {
		t.Fatalf("want skills.enabled=false, got %+v", c.Skills)
	}
	if len(c.Skills.Roots) != 1 || c.Skills.Roots[0] != "/opt/skills" {
		t.Fatalf("want roots=[/opt/skills], got %+v", c.Skills)
	}
}

func TestLoadCompactAtBounds(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		want    int
		ignored bool
	}{
		{name: "above 100 is read as unset", body: `{"compactAt": 150}`, ignored: true},
		{name: "negative is read as unset", body: `{"compactAt": -1}`, ignored: true},
		{name: "zero disables", body: `{"compactAt": 0}`, want: 0},
		{name: "default percent is accepted", body: `{"compactAt": 92}`, want: 92},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkCompactAt(t, tc.body, tc.want, tc.ignored)
		})
	}
}

func checkCompactAt(t *testing.T, body string, want int, ignored bool) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load(%s): %v", body, err)
	}
	if ignored {
		if cfg.CompactAt != nil || len(cfg.Ignored) != 1 || cfg.Ignored[0].Key != compactAtKey {
			t.Fatalf("Load(%s) = CompactAt %v, ignored %+v, want compactAt read as unset", body, cfg.CompactAt, cfg.Ignored)
		}
		return
	}
	if cfg.CompactAt == nil || *cfg.CompactAt != want {
		t.Fatalf("CompactAt = %v, want %d", cfg.CompactAt, want)
	}
}

func TestValidateCompactStack(t *testing.T) {
	cases := []struct {
		name    string
		stack   []string
		wantErr bool
	}{
		{name: "empty stack is accepted", stack: nil},
		{name: "backend then plugins is accepted", stack: []string{"backend", "summarize"}},
		{name: "backend listed twice is refused", stack: []string{"backend", "backend"}, wantErr: true},
		{name: "plugin listed twice is refused", stack: []string{"a", "b", "a"}, wantErr: true},
		{name: "blank name is refused", stack: []string{"backend", " "}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateCompactStack(tc.stack); (err != nil) != tc.wantErr {
				t.Fatalf("ValidateCompactStack(%v) = %v, want error %t", tc.stack, err, tc.wantErr)
			}
		})
	}
}

func TestValidateContextLimits(t *testing.T) {
	cases := []struct {
		name    string
		limits  map[string]int
		wantErr bool
	}{
		{name: "absent table is accepted", limits: nil},
		{name: "positive sizes are accepted", limits: map[string]int{"cedar": 400_000, "banyan": 1}},
		{name: "zero is refused", limits: map[string]int{"cedar": 0}, wantErr: true},
		{name: "negative is refused", limits: map[string]int{"cedar": -1}, wantErr: true},
		{name: "empty vendor is refused", limits: map[string]int{"": 400_000}, wantErr: true},
		{name: "blank vendor is refused", limits: map[string]int{"  ": 400_000}, wantErr: true},
		{name: "one vendor in two cases is refused", limits: map[string]int{"cedar": 400_000, "Cedar": 300_000}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateContextLimits(tc.limits); (err != nil) != tc.wantErr {
				t.Fatalf("ValidateContextLimits(%v) = %v, want error %t", tc.limits, err, tc.wantErr)
			}
		})
	}
}

func TestLoadReadsContextLimits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"contextLimits": {"cedar": 400000}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ContextLimits["cedar"] != 400_000 {
		t.Fatalf("ContextLimits = %v, want cedar 400000", cfg.ContextLimits)
	}
}

func TestAccountFallbackIsOffUnlessEnabled(t *testing.T) {
	cases := map[string]struct {
		json string
		want bool
	}{
		"absent":   {json: `{}`, want: false},
		"no flag":  {json: `{"accounts":{}}`, want: false},
		"disabled": {json: `{"accounts":{"fallback":false}}`, want: false},
		"enabled":  {json: `{"accounts":{"fallback":true}}`, want: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tc.json), 0o644); err != nil {
				t.Fatal(err)
			}
			c, err := Load(path)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got := c.AccountFallback(); got != tc.want {
				t.Fatalf("AccountFallback() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDeviceListenIsOffUnlessAnAddressIsSet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DeviceListen != "" {
		t.Fatalf("DeviceListen = %q, want the empty address that listens for no device", cfg.DeviceListen)
	}
}

func TestLoadReadsDeviceListen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"deviceListen": "192.0.2.10:8443"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DeviceListen != "192.0.2.10:8443" {
		t.Fatalf("DeviceListen = %q, want the configured address", cfg.DeviceListen)
	}
}
