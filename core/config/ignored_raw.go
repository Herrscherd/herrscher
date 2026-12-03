package config

import (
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

func objectAt(value json.RawMessage, path []string) (map[string]json.RawMessage, bool) {
	for _, segment := range path {
		next, found := stepInto(value, segment)
		if !found {
			return nil, false
		}
		value = next
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(value, &object) != nil || object == nil {
		return nil, false
	}
	return object, true
}

func withEntries(value json.RawMessage, path []string, entries map[string]json.RawMessage) (json.RawMessage, error) {
	if len(path) == 0 {
		return json.Marshal(entries)
	}
	object := make(map[string]json.RawMessage)
	if value != nil && json.Unmarshal(value, &object) != nil {
		object = make(map[string]json.RawMessage)
	}
	name := path[0]
	for spelled := range object {
		if strings.EqualFold(spelled, name) {
			name = spelled
		}
	}
	child, err := withEntries(object[name], path[1:], entries)
	if err != nil {
		return nil, err
	}
	object[name] = child
	return json.Marshal(object)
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
