// Package config loads the daemon's declarative defaults from a user-authored
// ~/.config/herrscher/config.json. The daemon only ever READS this file (it never
// rewrites it), so it is safe to comment and hand-edit, unlike state.json,
// which the daemon rewrites atomically on every /set.
//
// Secrets never live here: gateway tokens/channel ids and any owner
// token material stay in the 0600 env file. config.json carries only non-secret
// knobs and declarative runtime defaults.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/outbox"
)

// HomeRef mirrors state.HomeRef so config.json can declare the session home
// without this low-level package importing state.
type HomeRef struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

// Config is the parsed config.json. Every field is optional; an absent field
// falls through to the next source in the precedence chain (env / built-in
// default for knobs, live state.json for the declarative runtime fields).
type Config struct {
	Language string `json:"language,omitempty"`
	// Daemon knobs (precedence: explicit flag > env > this > built-in default).
	Cmd             string          `json:"cmd"`
	HealthAddr      string          `json:"healthAddr"`
	DeviceListen    string          `json:"deviceListen"`
	DeviceTailscale DeviceTailscale `json:"deviceTailscale"`
	DeviceAnnounce  *bool           `json:"deviceAnnounce,omitempty"`
	StatusChannel   string          `json:"statusChannel"`
	Instance        string          `json:"instance"`
	Owner           string          `json:"owner"`
	CompactAt       *int            `json:"compactAt,omitempty"`
	CompactStack    []string        `json:"compactStack,omitempty"`
	ContextLimits   map[string]int  `json:"contextLimits,omitempty"`
	// Stale threshold for `session clean`: sessions inactive longer than this
	// many days are reported as stale. 0 disables stale detection. Unset (zero)
	// means the built-in default (14) is applied by the caller.
	SessionMaxIdleDays int `json:"sessionMaxIdleDays,omitempty"`
	OutboundFileMaxMB  int `json:"outboundFileMaxMB,omitempty"`

	// Declarative runtime defaults (precedence: live state.json > this > empty).
	Home      *HomeRef `json:"home"`
	Workspace string   `json:"workspace"`
	Source    string   `json:"source"`

	Skills *SkillsConfig `json:"skills,omitempty"`

	Accounts *AccountsConfig `json:"accounts,omitempty"`

	// Keys configures the local API key proxy. Absent means no proxy.
	Keys *KeysConfig `json:"keys,omitempty"`

	Telemetry *TelemetryConfig `json:"telemetry,omitempty"`

	SelfTools *SelfToolsConfig `json:"selfTools,omitempty"`

	IssueTriggers map[string]IssueTriggerConfig `json:"issueTriggers,omitempty"`

	ContextDelta *ContextDeltaConfig `json:"contextDelta,omitempty"`

	StablePrefix *StablePrefixConfig `json:"stablePrefix,omitempty"`

	Approvals *ApprovalsConfig `json:"approvals,omitempty"`
}

// PluginWritesKey is the config key of how a session's agent role treats the
// verbs plugins contribute that are not declared read only.
const PluginWritesKey = "approvals.pluginWrites"

// ApprovalsConfig configures the approvals of the daemon. PluginWrites is
// allow, ask, or empty for the default.
type ApprovalsConfig struct {
	PluginWrites string `json:"pluginWrites,omitempty"`
}

// ErrPluginWrites reports a treatment of the plugin writes that is none of
// allow and ask.
var ErrPluginWrites = errors.New("the accepted values are allow and ask")

// ValidatePluginWrites accepts allow, ask, letter case and surrounding spaces
// aside, and the empty value, which means the default. Load does not call it:
// the daemon reads any other value as ask and warns, so only config set refuses
// it.
func ValidatePluginWrites(value string) error {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "allow", "ask":
		return nil
	}
	return fmt.Errorf("%s %q: %w", PluginWritesKey, value, ErrPluginWrites)
}

// PluginWrites is the treatment of the plugin writes the configuration asks
// for, empty when it says none.
func (c Config) PluginWrites() string {
	if c.Approvals == nil {
		return ""
	}
	return c.Approvals.PluginWrites
}

// ContextDeltaConfig configures the context delta: a block is sent only when it changed since the previous turn of a session that keeps its history. A nil Enabled means off.
type ContextDeltaConfig struct {
	Enabled *bool `json:"enabled,omitempty"`
}

// ContextDeltaEnabled reports whether the configuration turns the context delta on.
func (c Config) ContextDeltaEnabled() bool {
	return c.ContextDelta != nil && c.ContextDelta.Enabled != nil && *c.ContextDelta.Enabled
}

// StablePrefixConfig configures the stable prefix: the blocks that do not change from one turn to the next (delegation, capabilities, identity) are injected before the blocks that do (skills, memory). A nil Enabled means off.
type StablePrefixConfig struct {
	Enabled *bool `json:"enabled,omitempty"`
}

// StablePrefixEnabled reports whether the configuration turns the stable prefix on.
func (c Config) StablePrefixEnabled() bool {
	return c.StablePrefix != nil && c.StablePrefix.Enabled != nil && *c.StablePrefix.Enabled
}

// SelfToolsConfig configures the herrscher MCP server a session gets. A nil Enabled means on; Expose is core or all.
type SelfToolsConfig struct {
	Enabled *bool  `json:"enabled,omitempty"`
	Expose  string `json:"expose,omitempty"`
}

// SelfToolsOff reports whether the configuration turns the self tools off.
func (c Config) SelfToolsOff() bool {
	return c.SelfTools != nil && c.SelfTools.Enabled != nil && !*c.SelfTools.Enabled
}

// SelfToolsExpose is the exposure the configuration asks for, empty when it says none.
func (c Config) SelfToolsExpose() string {
	if c.SelfTools == nil {
		return ""
	}
	return c.SelfTools.Expose
}

// TelemetryConfig configures the turn telemetry. A nil pointer, or a nil Enabled,
// leaves the export to the OpenTelemetry environment variables.
type TelemetryConfig struct {
	Enabled *bool `json:"enabled,omitempty"`
}

// TelemetryOff reports whether the configuration turns the turn telemetry off, even
// when an OTLP endpoint is set in the environment.
func (c Config) TelemetryOff() bool {
	return c.Telemetry != nil && c.Telemetry.Enabled != nil && !*c.Telemetry.Enabled
}

// SkillsConfig configures cross-backend skill injection. A nil pointer, or a nil
// Enabled, means the feature is on. Roots are extra skill roots appended after
// the built-in workspace and global (~/.claude/skills) defaults.
type SkillsConfig struct {
	Enabled *bool    `json:"enabled,omitempty"`
	Roots   []string `json:"roots,omitempty"`
}

// AccountsConfig configures how a new session picks its account. A nil Fallback
// means off: a new session keeps the account it was planned on.
type AccountsConfig struct {
	Fallback *bool `json:"fallback,omitempty"`
}

// AccountFallback reports whether a new session moves to another account of its
// vendor when the planned one has no quota left.
func (c Config) AccountFallback() bool {
	return c.Accounts != nil && c.Accounts.Fallback != nil && *c.Accounts.Fallback
}

const bytesPerMegabyte int64 = 1 << 20

const maxOutboundFileMegabytes = 1024

var (
	errOutboundFileTooLarge = errors.New("the largest file is over the maximum")
	errOutboundFileNegative = errors.New("the largest file cannot be negative")
)

func validateOutboundFileMaxMB(megabytes int) error {
	if megabytes < 0 {
		return fmt.Errorf("%w: %d MB", errOutboundFileNegative, megabytes)
	}
	if megabytes > maxOutboundFileMegabytes {
		return fmt.Errorf("%w: %d MB, the maximum is %d MB", errOutboundFileTooLarge, megabytes, maxOutboundFileMegabytes)
	}
	return nil
}

// EffectiveOutboundMaxBytes is the largest file, in bytes, a reply may carry: the
// configured megabytes, or the built-in default when none is set.
func (c Config) EffectiveOutboundMaxBytes() int64 {
	if c.OutboundFileMaxMB <= 0 {
		return outbox.DefaultMaxBytes
	}
	return int64(c.OutboundFileMaxMB) * bytesPerMegabyte
}

// DefaultPath returns where the daemon looks for config.json. It sits beside
// state.json: under $HERRSCHER_STATE_DIR if set, else
// ~/.config/herrscher.
func DefaultPath() string {
	if d := envx.Get("STATE_DIR"); d != "" {
		return filepath.Join(d, "config.json")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".config", "herrscher", "config.json")
	}
	return filepath.Join(home, ".config", "herrscher", "config.json")
}

// Load reads and parses config.json. A missing file yields a zero Config and no
// error (config.json is entirely optional). Full-line // comments are stripped
// before parsing so the file can be commented.
func Load(path string) (Config, error) {
	var cfg Config
	buf, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, fmt.Errorf("read %s: %w", path, err)
	}
	clean := stripComments(buf)
	if err := json.Unmarshal(clean, &cfg); err != nil {
		return cfg, fmt.Errorf("parse %s: %w", path, unmarshalCause(clean, err))
	}
	if err := validateLoaded(cfg); err != nil {
		return cfg, fmt.Errorf("parse %s: %w", path, err)
	}
	return cfg, nil
}

// SwitchSource names where a switch value was read, and is the label the English message shows.
type SwitchSource string

// The places a switch can be read from, in the order the operator meets them.
const (
	ContextDeltaFromConfig    SwitchSource = "contextDelta.enabled in config.json"
	ContextDeltaFromEnv       SwitchSource = "HERRSCHER_CONTEXT_DELTA"
	ContextDeltaFromAgentFile SwitchSource = "the agent's context-delta file"
	StablePrefixFromConfig    SwitchSource = "stablePrefix.enabled in config.json"
	StablePrefixFromEnv       SwitchSource = "HERRSCHER_STABLE_PREFIX"
	StablePrefixFromAgentFile SwitchSource = "the agent's stable-prefix file"
)

// The config keys whose values are switches.
const (
	ContextDeltaKey = "contextDelta.enabled"
	StablePrefixKey = "stablePrefix.enabled"
)

// SwitchValueError reports a switch whose value no source accepts. Key names the config key, the environment variable or the agent file it was read from, Source says where and Raw is the value as written, JSON text for config.json.
type SwitchValueError struct {
	Key    string
	Source SwitchSource
	Raw    string
}

const switchShownLimit = 64

// Shown is Raw cut to a short prefix, so an oversized value cannot flood a notice.
func (e SwitchValueError) Shown() string {
	end := 0
	for count := 0; count < switchShownLimit && end < len(e.Raw); count++ {
		_, size := utf8.DecodeRuneInString(e.Raw[end:])
		end += size
	}
	shown := strings.ToValidUTF8(e.Raw[:end], "�")
	if end < len(e.Raw) {
		return shown + "…"
	}
	return shown
}

// Error is the English fallback for any path that does not localize it; the host and the TUI render the words a person reads.
func (e SwitchValueError) Error() string {
	return fmt.Sprintf("invalid value %s for %s", e.Shown(), e.Source)
}

func switchSectionOf(field string) (string, SwitchSource, bool) {
	switch field {
	case ContextDeltaKey:
		return "contextDelta", ContextDeltaFromConfig, true
	case StablePrefixKey:
		return "stablePrefix", StablePrefixFromConfig, true
	}
	return "", "", false
}

func unmarshalCause(clean []byte, err error) error {
	typeErr, ok := errors.AsType[*json.UnmarshalTypeError](err)
	if !ok {
		return err
	}
	section, source, known := switchSectionOf(typeErr.Field)
	if !known {
		return err
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(clean, &top) != nil {
		return err
	}
	var body struct {
		Enabled json.RawMessage `json:"enabled"`
	}
	if json.Unmarshal(top[section], &body) != nil || body.Enabled == nil {
		return err
	}
	return SwitchValueError{Key: typeErr.Field, Source: source, Raw: string(body.Enabled)}
}

func validateLoaded(cfg Config) error {
	if cfg.CompactAt != nil {
		if err := contracts.ValidateAutoCompactPercent(*cfg.CompactAt); err != nil {
			return fmt.Errorf("compactAt: %w", err)
		}
	}
	if err := ValidateCompactStack(cfg.CompactStack); err != nil {
		return fmt.Errorf("compactStack: %w", err)
	}
	if err := ValidateContextLimits(cfg.ContextLimits); err != nil {
		return fmt.Errorf("contextLimits: %w", err)
	}
	if err := ValidateKeys(cfg.Keys); err != nil {
		return err
	}
	if err := ValidateDeviceListen(cfg.DeviceListen); err != nil {
		return fmt.Errorf("deviceListen: %w", err)
	}
	if err := cfg.DeviceTailscale.Validate(); err != nil {
		return fmt.Errorf("deviceTailscale: %w", err)
	}
	if err := validateOutboundFileMaxMB(cfg.OutboundFileMaxMB); err != nil {
		return fmt.Errorf("outboundFileMaxMB: %w", err)
	}
	if err := validateIssueTriggers(cfg.IssueTriggers); err != nil {
		return fmt.Errorf("issueTriggers: %w", err)
	}
	return nil
}

var (
	errEmptyStage      = errors.New("a stage name is empty")
	errDuplicateStage  = errors.New("a stage name is listed twice")
	errEmptyVendor     = errors.New("a vendor name is empty")
	errNotPositive     = errors.New("a window size must be a positive number of tokens")
	errDuplicateVendor = errors.New("a vendor is listed twice under spellings that differ only in case")
)

// ValidateContextLimits refuses a vendor with an empty name, a window size that is
// not a positive number of tokens, and a vendor listed twice in two spellings of
// its name. The vendors are checked in sorted order, so the first refusal is stable.
func ValidateContextLimits(limits map[string]int) error {
	seen := make(map[string]bool, len(limits))
	for _, vendor := range slices.Sorted(maps.Keys(limits)) {
		if strings.TrimSpace(vendor) == "" {
			return errEmptyVendor
		}
		if limits[vendor] <= 0 {
			return fmt.Errorf("%q: %w", vendor, errNotPositive)
		}
		key := strings.ToLower(vendor)
		if seen[key] {
			return fmt.Errorf("%q: %w", vendor, errDuplicateVendor)
		}
		seen[key] = true
	}
	return nil
}

// ValidateCompactStack refuses an empty stage name and a name listed twice, the
// stack running each stage once in the order given.
func ValidateCompactStack(stack []string) error {
	seen := make(map[string]bool, len(stack))
	for _, name := range stack {
		if strings.TrimSpace(name) == "" {
			return errEmptyStage
		}
		if seen[name] {
			return fmt.Errorf("%q: %w", name, errDuplicateStage)
		}
		seen[name] = true
	}
	return nil
}

func stripComments(data []byte) []byte {
	var out bytes.Buffer
	for _, line := range bytes.Split(data, []byte("\n")) {
		if bytes.HasPrefix(bytes.TrimSpace(line), []byte("//")) {
			continue
		}
		out.Write(line)
		out.WriteByte('\n')
	}
	return out.Bytes()
}

// Template returns a commented config.json scaffold. cmd pre-fills the "cmd"
// value (from `herrscher service install --cmd …`); empty leaves it "" so the daemon
// falls back to the built-in "claude" default. healthAddr pre-fills the
// "healthAddr" value (the install --health-addr default).
func Template(cmd, healthAddr string) string {
	cmdJSON := quoteJSON(cmd)
	healthJSON := quoteJSON(healthAddr)
	return `// herrscher config: declarative defaults the daemon reads at startup.
// Secrets (gateway tokens/channel ids, owner token) are NOT here;
// keep them in the 0600 env file (herrscher.env). The daemon never rewrites this
// file, so your comments and edits are safe.
//
// Precedence: CLI flag > env var > this file > built-in default.
// Only full-line // comments are supported (a trailing // in a value is kept).
{
  // Base bridged command for new sessions (sets model/effort/etc.).
  // A per-session "cmd:" option still overrides this. Example:
  //   "claude --model claude-opus-4-8 --effort low"   (Opus 4.8, low, 200k ctx)
  "cmd": ` + cmdJSON + `,

  // Health endpoint address; "" disables it.
  "healthAddr": ` + healthJSON + `,

  // Address where paired devices reach the daemon over mTLS, host:port; "" disables it.
  "deviceListen": "",

  // Tailscale route of the device listener: the daemon listens on the tailnet addresses of this node at this port,
  // and a device paired through it may then only connect from the tailnet node it paired from. 0 disables it.
  "deviceTailscale": {"port": 0},

  // Self-updating status embed channel id; "" disables it.
  "statusChannel": "",

  // Per-daemon instance slug namespacing shared gateway/git resources;
  // once the state holds an id, that id wins, and a different value here or
  // a different id derived from the owner refuses the start; on a state
  // without one, "" = taken from HERRSCHER_OWNER_ID, else generated by the
  // first herrscher serve.
  "instance": "",

  // Owner id; the per-daemon instance-id fallback (like HERRSCHER_OWNER_ID).
  "owner": "",

  // "session clean" stale threshold in days: sessions with no message for longer
  // are reported as stale (acted on only with all:true + stale). 0 disables.
  // Omit to use the built-in default of 14.
  // "sessionMaxIdleDays": 14,

  // Context window size in tokens, per vendor, for the compaction threshold and
  // the TUI gauge. HERRSCHER_CONTEXT_LIMIT overrides every entry. Omit to use the
  // built-in sizes.
  // "contextLimits": { "codex": 400000 },

  // Context delta, off by default: a backend that keeps its history then gets only
  // the context blocks that changed since the previous turn, once it has reported
  // input tokens in the session. Precedence: <home>/context-delta in an agent's
  // home, then HERRSCHER_CONTEXT_DELTA, then this key.
  // "contextDelta": { "enabled": true },

  // Stable prefix, off by default: the delegation, capabilities and identity blocks
  // come first in the prompt and the memory block last, so a backend that caches a
  // prefix of its input reuses those bytes. Precedence: <home>/stable-prefix in an
  // agent's home, then HERRSCHER_STABLE_PREFIX, then this key.
  // "stablePrefix": { "enabled": true },

  // Default session home (category or forum). Uncomment and fill to pin it:
  // "home": { "id": "123456789012345678", "type": "category" },

  // Default workspace root holding projects (absolute path).
  // A live "/set workspace …" overrides this.
  "workspace": "",

  // herrscher source checkout for "/service update" (absolute path).
  // A live "/set source …" overrides this.
  "source": ""
}
`
}

func quoteJSON(value string) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return strconv.Quote(value)
	}
	return string(encoded)
}
