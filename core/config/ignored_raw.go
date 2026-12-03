package config

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

const maskedString = "…"

func rawAt(value json.RawMessage, path []string) json.RawMessage {
	for _, segment := range path {
		next, found := stepInto(value, segment)
		if !found {
			return value
		}
		value = next
	}
	return value
}

func stepInto(value json.RawMessage, segment string) (json.RawMessage, bool) {
	if index, err := strconv.Atoi(segment); err == nil {
		var items []json.RawMessage
		if json.Unmarshal(value, &items) == nil && index >= 0 && index < len(items) {
			return items[index], true
		}
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(value, &object) != nil {
		return nil, false
	}
	return memberFolded(object, segment)
}

func orderedMembers(value json.RawMessage) ([]member, bool) {
	decoder := json.NewDecoder(bytes.NewReader(value))
	if open, err := decoder.Token(); err != nil || open != json.Delim('{') {
		return nil, false
	}
	var members []member
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, false
		}
		name, isName := token.(string)
		if !isName {
			return nil, false
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return nil, false
		}
		members = append(members, member{name: name, value: raw})
	}
	return members, true
}

func lastOfEach(members []member, identity func(string) string) []member {
	last := make(map[string]int, len(members))
	for index, entry := range members {
		last[identity(entry.name)] = index
	}
	kept := make([]member, 0, len(last))
	for index, entry := range members {
		if last[identity(entry.name)] == index {
			kept = append(kept, entry)
		}
	}
	return kept
}

func sameName(name string) string { return name }

func mergedObjects(values []json.RawMessage, path []string) (json.RawMessage, bool) {
	var all []member
	for _, value := range values {
		members, isObject := orderedMembers(value)
		if !isObject {
			return nil, false
		}
		all = append(all, members...)
	}
	if len(path) == 0 {
		return encodeMembers(all), true
	}
	var inner []json.RawMessage
	var rest []member
	for _, entry := range all {
		if strings.EqualFold(entry.name, path[0]) {
			inner = append(inner, entry.value)
			continue
		}
		rest = append(rest, entry)
	}
	if len(inner) == 0 {
		return encodeMembers(all), true
	}
	child, isObject := mergedObjects(inner, path[1:])
	if !isObject {
		return nil, false
	}
	return encodeMembers(append(rest, member{name: path[0], value: child})), true
}

func readMembers(value json.RawMessage) []member {
	members, isObject := orderedMembers(value)
	if !isObject {
		return nil
	}
	return lastOfEach(members, strings.ToLower)
}

func memberNamed(members []member, name string) (member, bool) {
	for _, entry := range members {
		if strings.EqualFold(entry.name, name) {
			return entry, true
		}
	}
	return member{}, false
}

func entriesAt(value json.RawMessage, path []string) ([]member, bool) {
	for _, segment := range path {
		found, present := memberNamed(readMembers(value), segment)
		if !present {
			return nil, false
		}
		value = found.value
	}
	members, isObject := orderedMembers(value)
	if !isObject {
		return nil, false
	}
	return lastOfEach(members, sameName), true
}

func withEntries(value json.RawMessage, path []string, entries []member) (json.RawMessage, error) {
	if len(path) == 0 {
		return encodeMembers(entries), nil
	}
	members, _ := orderedMembers(value)
	var child json.RawMessage
	position := len(members)
	for index, entry := range members {
		if strings.EqualFold(entry.name, path[0]) {
			child, position = entry.value, index
		}
	}
	rebuilt, err := withEntries(child, path[1:], entries)
	if err != nil {
		return nil, err
	}
	if position == len(members) {
		members = append(members, member{name: path[0]})
	}
	members[position].value = rebuilt
	return encodeMembers(members), nil
}

func encodeMembers(members []member) json.RawMessage {
	var out bytes.Buffer
	out.WriteByte('{')
	for index, entry := range members {
		if index > 0 {
			out.WriteByte(',')
		}
		name, err := json.Marshal(entry.name)
		if err != nil {
			name = []byte(strconv.Quote(entry.name))
		}
		out.Write(name)
		out.WriteByte(':')
		out.Write(entry.value)
	}
	out.WriteByte('}')
	return out.Bytes()
}

func pointerEscaped(segments ...string) string {
	escaped := make([]string, len(segments))
	for index, segment := range segments {
		escaped[index] = strings.ReplaceAll(strings.ReplaceAll(segment, "~", "~0"), "/", "~1")
	}
	return strings.Join(escaped, keySeparator)
}

func pointerUnescaped(field string) string {
	return strings.ReplaceAll(strings.ReplaceAll(field, "~1", "/"), "~0", "~")
}

func pointerSegments(field string) []string {
	trimmed := strings.TrimPrefix(field, keySeparator)
	if trimmed == "" {
		return nil
	}
	segments := strings.Split(trimmed, keySeparator)
	for index, segment := range segments {
		segments[index] = pointerUnescaped(segment)
	}
	return segments
}

func maskedText(value json.RawMessage) string {
	var decoded any
	if json.Unmarshal(value, &decoded) != nil {
		return maskedString
	}
	hidden := masked(decoded)
	if text, isText := hidden.(string); isText {
		return text
	}
	encoded, err := json.Marshal(hidden)
	if err != nil {
		return maskedString
	}
	return string(encoded)
}

func masked(value any) any {
	switch typed := value.(type) {
	case string:
		return maskedString
	case []any:
		out := make([]any, len(typed))
		for index, item := range typed {
			out[index] = masked(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(typed))
		for name, item := range typed {
			out[name] = masked(item)
		}
		return out
	}
	return value
}

func maskedValue(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return maskedString
	}
	return maskedText(encoded)
}

func jsonValueWord(value string) string {
	word, rest, _ := strings.Cut(value, " ")
	if word == "bool" {
		word = "boolean"
	}
	if rest == "" {
		return word
	}
	return word + " " + rest
}

func jsonTypeWord(typeErr *json.UnmarshalTypeError) string {
	target := typeErr.Type
	for target != nil && target.Kind().String() == "ptr" {
		target = target.Elem()
	}
	if target == nil {
		return "another type"
	}
	switch kind := target.Kind().String(); {
	case kind == "bool":
		return "boolean"
	case kind == "string":
		return "string"
	case strings.HasPrefix(kind, "int"), strings.HasPrefix(kind, "uint"), strings.HasPrefix(kind, "float"):
		return "number"
	case kind == "struct", kind == "map":
		return "object"
	case kind == "slice", kind == "array":
		return "array"
	}
	return "another type"
}
