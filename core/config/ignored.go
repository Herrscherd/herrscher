package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Fallback is what the daemon reads in place of a config value it does not accept.
type Fallback int

const (
	// FallbackUnset reads the key as if config.json did not set it, so its built-in default applies.
	FallbackUnset Fallback = iota
	// FallbackOff turns off what the key configures.
	FallbackOff
	// FallbackAsk puts the verbs the key governs to the operator.
	FallbackAsk
)

// String is the stable name of the fallback, the one health carries.
func (f Fallback) String() string {
	switch f {
	case FallbackUnset:
		return "unset"
	case FallbackOff:
		return "off"
	case FallbackAsk:
		return "ask"
	}
	return "unset"
}

var (
	// ErrWrongType reports a config value whose JSON type is not the one the daemon reads.
	ErrWrongType = errors.New("the JSON type is not the one the daemon reads")
	// ErrNotADocument reports a config.json whose top level is not a JSON object.
	ErrNotADocument = errors.New("config.json is not a JSON object")
)

// IgnoredValue is a config.json value the daemon does not accept and reads as Fallback: Key is the dotted key, Value the value as written (the text of a string, the JSON text of anything else) and Reason why it is refused.
type IgnoredValue struct {
	Key      string
	Value    string
	Reason   error
	Fallback Fallback
}

// Shown is Value cut to a short prefix and quoted, so an oversized value cannot flood a warning.
func (v IgnoredValue) Shown() string {
	return strconv.Quote(shortened(v.Value))
}

// RefusedValueError is the refusal config set gives for a value the daemon would ignore, under the key it edits.
type RefusedValueError struct {
	Value IgnoredValue
}

// Error names the key, the value and the reason.
func (e RefusedValueError) Error() string {
	return fmt.Sprintf("%s %s: %v", e.Value.Key, e.Value.Shown(), e.Value.Reason)
}

// Unwrap returns the reason, so a caller matches its sentinel.
func (e RefusedValueError) Unwrap() error {
	return e.Value.Reason
}

type section struct {
	name      string
	wrongType func(*Config) Fallback
	repair    func(*Config) []IgnoredValue
}

func readUnset(*Config) Fallback { return FallbackUnset }

func readOff(*Config) Fallback { return FallbackOff }

func sections() []section {
	return []section{
		{name: "language", wrongType: readUnset},
		{name: "cmd", wrongType: readUnset},
		{name: "healthAddr", wrongType: readUnset},
		{name: deviceListenKey, wrongType: readOff, repair: repairDeviceListen},
		{name: "deviceTailscale", wrongType: readOff, repair: repairDeviceTailscale},
		{name: "deviceAnnounce", wrongType: announceOff},
		{name: "statusChannel", wrongType: readUnset},
		{name: "instance"},
		{name: "owner"},
		{name: compactAtKey, wrongType: readUnset, repair: repairCompactAt},
		{name: compactStackKey, wrongType: readUnset, repair: repairCompactStack},
		{name: contextLimitsKey, wrongType: readUnset, repair: repairContextLimits},
		{name: "sessionMaxIdleDays", wrongType: readUnset},
		{name: outboundFileMaxMBKey, wrongType: readUnset, repair: repairOutboundFileMaxMB},
		{name: "home", wrongType: readUnset},
		{name: "workspace", wrongType: readUnset},
		{name: "source", wrongType: readUnset},
		{name: "skills", wrongType: skillsOff},
		{name: "accounts", wrongType: readUnset},
		{name: keysKey, wrongType: readUnset, repair: repairKeys},
		{name: "telemetry", wrongType: telemetryOff},
		{name: "selfTools", wrongType: selfToolsOff},
		{name: issueTriggersKey, wrongType: readUnset, repair: repairIssueTriggers},
		{name: "contextDelta", wrongType: readOff},
		{name: "stablePrefix", wrongType: readOff},
		{name: approvalsKey, wrongType: pluginWritesAsk, repair: repairPluginWrites},
	}
}

func sectionNamed(name string) (section, bool) {
	for _, known := range sections() {
		if strings.EqualFold(known.name, name) {
			return known, true
		}
	}
	return section{}, false
}

func off() *bool {
	value := false
	return &value
}

func announceOff(cfg *Config) Fallback {
	cfg.DeviceAnnounce = off()
	return FallbackOff
}

func skillsOff(cfg *Config) Fallback {
	cfg.Skills = &SkillsConfig{Enabled: off()}
	return FallbackOff
}

func telemetryOff(cfg *Config) Fallback {
	cfg.Telemetry = &TelemetryConfig{Enabled: off()}
	return FallbackOff
}

func selfToolsOff(cfg *Config) Fallback {
	cfg.SelfTools = &SelfToolsConfig{Enabled: off()}
	return FallbackOff
}

func pluginWritesAsk(cfg *Config) Fallback {
	cfg.Approvals = &ApprovalsConfig{PluginWrites: pluginWritesAskValue}
	return FallbackAsk
}

func decode(clean []byte) (Config, error) {
	var cfg Config
	members, err := topLevelMembers(clean)
	if err != nil {
		return cfg, err
	}
	for _, member := range members {
		if err := decodeMember(&cfg, member); err != nil {
			return cfg, err
		}
	}
	for _, known := range sections() {
		if known.repair != nil {
			cfg.Ignored = append(cfg.Ignored, known.repair(&cfg)...)
		}
	}
	return cfg, nil
}

type member struct {
	name  string
	value json.RawMessage
}

func topLevelMembers(clean []byte) ([]member, error) {
	var top json.RawMessage
	if err := json.Unmarshal(clean, &top); err != nil {
		return nil, err
	}
	if bytes.Equal(top, []byte("null")) {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(top))
	if open, err := decoder.Token(); err != nil || open != json.Delim('{') {
		return nil, ErrNotADocument
	}
	var members []member
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		name, isName := token.(string)
		if !isName {
			return nil, ErrNotADocument
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		members = append(members, member{name: name, value: value})
	}
	return members, nil
}

func decodeMember(cfg *Config, entry member) error {
	object, err := json.Marshal(map[string]json.RawMessage{entry.name: entry.value})
	if err != nil {
		return fmt.Errorf("%s: %w", entry.name, err)
	}
	var probe Config
	decodeErr := json.Unmarshal(object, &probe)
	if decodeErr == nil {
		return json.Unmarshal(object, cfg)
	}
	key, reason := wrongTypeOf(entry.name, decodeErr)
	known, found := sectionNamed(entry.name)
	if !found || known.wrongType == nil {
		return fmt.Errorf("%s: %w", key, reason)
	}
	cfg.Ignored = append(cfg.Ignored, IgnoredValue{Key: key, Value: rawText(rawAt(entry.value, strings.Split(key, keySeparator)[1:])), Reason: reason, Fallback: known.wrongType(cfg)})
	return nil
}

func wrongTypeOf(name string, err error) (string, error) {
	typeErr, ok := errors.AsType[*json.UnmarshalTypeError](err)
	if !ok {
		return name, fmt.Errorf("%w: %w", ErrWrongType, err)
	}
	key := typeErr.Field
	if key == "" {
		key = name
	}
	return key, fmt.Errorf("%w: %s where it reads %s", ErrWrongType, typeErr.Value, typeErr.Type)
}

func rawAt(value json.RawMessage, path []string) json.RawMessage {
	for _, segment := range path {
		var object map[string]json.RawMessage
		if json.Unmarshal(value, &object) != nil {
			return value
		}
		next, found := memberFolded(object, segment)
		if !found {
			return value
		}
		value = next
	}
	return value
}

func memberFolded(object map[string]json.RawMessage, name string) (json.RawMessage, bool) {
	if value, exact := object[name]; exact {
		return value, true
	}
	for spelled, value := range object {
		if strings.EqualFold(spelled, name) {
			return value, true
		}
	}
	return nil, false
}

func rawText(value json.RawMessage) string {
	var text string
	if json.Unmarshal(value, &text) == nil {
		return text
	}
	var compact bytes.Buffer
	if json.Compact(&compact, value) != nil {
		return string(value)
	}
	return compact.String()
}

func textOf(value any) string {
	if text, isText := value.(string); isText {
		return text
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(encoded)
}

func ignore(key string, value any, reason error, fallback Fallback) IgnoredValue {
	return IgnoredValue{Key: key, Value: textOf(value), Reason: reason, Fallback: fallback}
}

const shownLimit = 64

func shortened(raw string) string {
	end := 0
	for count := 0; count < shownLimit && end < len(raw); count++ {
		_, size := utf8.DecodeRuneInString(raw[end:])
		end += size
	}
	shown := strings.ToValidUTF8(raw[:end], "�")
	if end < len(raw) {
		return shown + "…"
	}
	return shown
}

func touches(edited, ignored string) bool {
	edited, ignored = strings.ToLower(edited), strings.ToLower(ignored)
	return edited == ignored || strings.HasPrefix(ignored, edited+keySeparator) || strings.HasPrefix(edited, ignored+keySeparator)
}
