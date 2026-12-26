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
	fallbackCount
)

// Fallbacks lists every Fallback value, in declaration order.
func Fallbacks() []Fallback {
	all := make([]Fallback, 0, fallbackCount)
	for value := range fallbackCount {
		all = append(all, value)
	}
	return all
}

// String is the stable name of the fallback, the one health carries.
func (f Fallback) String() string {
	names := fallbackNames()
	if f < 0 || f >= fallbackCount || names[f] == "" {
		return fmt.Sprintf("Fallback(%d)", int(f))
	}
	return names[f]
}

func fallbackNames() [fallbackCount]string {
	return [fallbackCount]string{
		FallbackUnset: "unset",
		FallbackOff:   "off",
		FallbackAsk:   "ask",
	}
}

var (
	// ErrWrongType reports a config value whose JSON type is not the one the daemon reads.
	ErrWrongType = errors.New("the JSON type is not the one the daemon reads")
	// ErrNotADocument reports a config.json whose top level is not a JSON object.
	ErrNotADocument = errors.New("config.json is not a JSON object")
)

// IgnoredValue is a config.json value the daemon does not accept and reads as Fallback: Key is the dotted key of what fell back, a whole section or one entry of it, Value the value as written (the text of a string, the JSON text of anything else, the JSON text with every string masked under keys) and Reason why it is refused.
type IgnoredValue struct {
	Key      string
	Value    string
	Reason   error
	Fallback Fallback
}

// Shown is Value cut to a short prefix and quoted, so an oversized value cannot flood a warning.
func (v IgnoredValue) Shown() string {
	return strconv.Quote(Shortened(v.Value))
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
	entries   []string
	masked    bool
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
		{name: contextLimitsKey, wrongType: readUnset, repair: repairContextLimits, entries: []string{}},
		{name: "sessionMaxIdleDays", wrongType: readUnset},
		{name: outboundFileMaxMBKey, wrongType: readUnset, repair: repairOutboundFileMaxMB},
		{name: "home", wrongType: readUnset},
		{name: "workspace", wrongType: readUnset},
		{name: "source", wrongType: readUnset},
		{name: "skills", wrongType: skillsOff},
		{name: "accounts", wrongType: readUnset},
		{name: keysKey, wrongType: readUnset, repair: repairKeys, entries: []string{"providers"}, masked: true},
		{name: "telemetry", wrongType: telemetryOff},
		{name: "selfTools", wrongType: selfToolsOff},
		{name: issueTriggersKey, wrongType: readUnset, repair: repairIssueTriggers, entries: []string{}},
		{name: "contextDelta", wrongType: readOff},
		{name: "stablePrefix", wrongType: readOff},
		{name: approvalsKey, wrongType: pluginWritesAsk, repair: repairPluginWrites},
		{name: backendsKey, wrongType: readUnset, entries: []string{}},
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
	cfg.Approvals = &ApprovalsConfig{PluginWrites: PluginWritesAsk.String()}
	return FallbackAsk
}

func decode(clean []byte) (Config, error) {
	var cfg Config
	members, err := topLevelMembers(clean)
	if err != nil {
		return cfg, err
	}
	var fellBack []section
	for _, group := range groupedByName(members) {
		known, wrongType, err := decodeGroup(&cfg, group)
		if err != nil {
			return cfg, err
		}
		if wrongType {
			fellBack = append(fellBack, known)
		}
	}
	for _, known := range fellBack {
		known.wrongType(&cfg)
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
	members, isObject := orderedMembers(top)
	if !isObject {
		return nil, ErrNotADocument
	}
	return members, nil
}

func groupedByName(members []member) [][]member {
	position := make(map[string]int)
	var groups [][]member
	for _, entry := range members {
		folded := strings.ToLower(entry.name)
		index, seen := position[folded]
		if !seen {
			index = len(groups)
			position[folded] = index
			groups = append(groups, nil)
		}
		groups[index] = append(groups[index], entry)
	}
	return groups
}

func decodeGroup(cfg *Config, occurrences []member) (section, bool, error) {
	known, found := sectionNamed(occurrences[0].name)
	if found && known.entries != nil {
		occurrences = mergedOccurrences(known, occurrences)
		var dropped []IgnoredValue
		occurrences[0].value, dropped = dropRefusedEntries(known, occurrences[0].name, occurrences[0].value)
		cfg.Ignored = append(cfg.Ignored, dropped...)
	}
	for _, entry := range occurrences {
		decodeErr := decodeSection(entry.name, entry.value, &Config{})
		if decodeErr == nil {
			continue
		}
		field, reason := wrongTypeOf(entry.name, decodeErr)
		if !found || known.wrongType == nil {
			return section{}, false, fmt.Errorf("%s: %w", field, reason)
		}
		_, inside, _ := strings.Cut(field, keySeparator)
		cfg.Ignored = append(cfg.Ignored, IgnoredValue{Key: entry.name, Value: known.shown(rawAt(entry.value, pointerSegments(inside))), Reason: reason, Fallback: known.wrongType(&Config{})})
		return known, true, nil
	}
	for _, entry := range occurrences {
		if err := decodeSection(entry.name, entry.value, cfg); err != nil {
			return section{}, false, fmt.Errorf("%s: %w", entry.name, err)
		}
	}
	return known, false, nil
}

func mergedOccurrences(known section, occurrences []member) []member {
	values := make([]json.RawMessage, 0, len(occurrences))
	for _, entry := range occurrences {
		values = append(values, entry.value)
	}
	merged, isObject := mergedObjects(values, known.entries)
	if !isObject {
		return occurrences
	}
	return []member{{name: occurrences[len(occurrences)-1].name, value: merged}}
}

func decodeSection(name string, value json.RawMessage, into *Config) error {
	object, err := json.Marshal(map[string]json.RawMessage{name: value})
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return json.Unmarshal(object, into)
}

func dropRefusedEntries(known section, name string, value json.RawMessage) (json.RawMessage, []IgnoredValue) {
	entries, isObject := entriesAt(value, known.entries)
	if !isObject {
		return value, nil
	}
	prefix := pointerEscaped(append([]string{known.name}, known.entries...)...)
	kept := make([]member, 0, len(entries))
	var dropped []IgnoredValue
	for _, entry := range entries {
		alone, err := withEntries(nil, known.entries, []member{entry})
		if err != nil {
			return value, nil
		}
		if decodeErr := decodeSection(name, alone, &Config{}); decodeErr != nil {
			field, reason := wrongTypeOf(name, decodeErr)
			inside := strings.TrimPrefix(field, prefix+keySeparator+pointerEscaped(entry.name))
			key := strings.Join(append(append([]string{name}, known.entries...), entry.name), keySeparator)
			dropped = append(dropped, IgnoredValue{Key: key, Value: known.shown(rawAt(entry.value, pointerSegments(inside))), Reason: reason, Fallback: FallbackUnset})
			continue
		}
		kept = append(kept, entry)
	}
	rebuilt, err := withEntries(value, known.entries, kept)
	if err != nil {
		return value, dropped
	}
	return rebuilt, dropped
}

func (s section) shown(value json.RawMessage) string {
	if s.masked {
		return maskedText(value)
	}
	return rawText(value)
}

func wrongTypeOf(name string, err error) (string, error) {
	typeErr, ok := errors.AsType[*json.UnmarshalTypeError](err)
	if !ok {
		return name, fmt.Errorf("%w: %w", ErrWrongType, err)
	}
	field := typeErr.Field
	if field == "" {
		field = pointerEscaped(name)
	}
	return field, fmt.Errorf("%w: %s holds %s where the daemon reads %s", ErrWrongType, pointerUnescaped(field), jsonValueWord(typeErr.Value), jsonTypeWord(typeErr))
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

// Shortened is raw cut to a short prefix with an ellipsis, invalid UTF-8 replaced, so an oversized value cannot flood a notice.
func Shortened(raw string) string {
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
