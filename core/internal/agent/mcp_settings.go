package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
)

const (
	managedServersKey = "enabledMcpjsonServers"
	keyPermissions    = "permissions"
	keyAllow          = "allow"
)

type ownedSetting struct {
	Path  []string        `json:"path"`
	Value json.RawMessage `json:"value"`
}

type hookGroup struct {
	Event string          `json:"event"`
	Group json.RawMessage `json:"group"`
}

type settingsFootprint struct {
	Created bool           `json:"created"`
	Servers []string       `json:"servers,omitempty"`
	Owned   []ownedSetting `json:"owned,omitempty"`
	Allow   []string       `json:"allow,omitempty"`
	Groups  []hookGroup    `json:"groups,omitempty"`
}

// SettingsFormatError reports a Claude settings file that is not a JSON object, into which Herrscher refuses to merge.
type SettingsFormatError struct {
	Path string
}

func (e *SettingsFormatError) Error() string {
	return e.Path + " is not a JSON object, refusing to merge Herrscher's settings into it"
}

// SettingsKeyError reports a setting Herrscher manages that the settings file already holds with a value Herrscher did not write, which it refuses to overwrite.
type SettingsKeyError struct {
	Path string
	Key  string
}

func (e *SettingsKeyError) Error() string {
	return fmt.Sprintf("%s already sets %s to a value Herrscher did not write, refusing to overwrite it", e.Path, e.Key)
}

// SettingsDriftError reports settings Herrscher wrote that were edited by hand since, which a clear keeps as they are.
type SettingsDriftError struct {
	Path string
	Keys []string
}

func (e *SettingsDriftError) Error() string {
	return fmt.Sprintf("%s changed %s since Herrscher wrote it: the change was cancelled and the previous MCP servers were put back, put back the value Herrscher wrote or remove that key by hand, then run the command again", e.Path, strings.Join(e.Keys, ", "))
}

func sortedServerNames(servers []MCPServer) []string {
	names := make([]string, 0, len(servers))
	for idx := range servers {
		names = append(names, servers[idx].Name)
	}
	slices.Sort(names)
	return names
}

func readSettingsObject(home homeFS) (map[string]json.RawMessage, bool, error) {
	raw, err := home.read(settingsRel)
	if errors.Is(err, fs.ErrNotExist) {
		return make(map[string]json.RawMessage), false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", settingsRel, err)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return make(map[string]json.RawMessage), true, nil
	}
	document, err := decodeSettingsObject(raw)
	if err != nil {
		return nil, true, err
	}
	return document, true, nil
}

func decodeSettingsObject(raw []byte) (map[string]json.RawMessage, error) {
	var document map[string]json.RawMessage
	if err := json.Unmarshal(raw, &document); err != nil || document == nil {
		return nil, &SettingsFormatError{Path: settingsRel}
	}
	return document, nil
}

func decodeObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return nil, false
	}
	return object, true
}

func writeSettingsObject(home homeFS, document map[string]json.RawMessage) error {
	out, err := encodeJSON(document)
	if err != nil {
		return fmt.Errorf("render %s: %w", settingsRel, err)
	}
	if err := home.write(settingsRel, out, fileMode); err != nil {
		return fmt.Errorf("write %s: %w", settingsRel, err)
	}
	return nil
}

func sameJSON(left, right []byte) bool {
	var compactLeft, compactRight bytes.Buffer
	if json.Compact(&compactLeft, left) != nil || json.Compact(&compactRight, right) != nil {
		return false
	}
	return bytes.Equal(compactLeft.Bytes(), compactRight.Bytes())
}

func containsJSON(list []json.RawMessage, value json.RawMessage) bool {
	return slices.ContainsFunc(list, func(item json.RawMessage) bool {
		return sameJSON(item, value)
	})
}

func managedValueMatches(raw json.RawMessage, servers []string) bool {
	var listed []string
	return json.Unmarshal(raw, &listed) == nil && slices.Equal(listed, servers)
}

func writeSettingsPlan(home homeFS, recorded *footprints, servers []string, template map[string]json.RawMessage) error {
	var prev settingsFootprint
	if recorded.Settings != nil {
		prev = *recorded.Settings
	}
	document, existed, err := readSettingsObject(home)
	if err != nil {
		return err
	}
	before := maps.Clone(document)
	if _, err := undoSettings(document, prev); err != nil {
		return err
	}
	next := settingsFootprint{Created: !existed || prev.Created}
	if len(servers) > 0 {
		if err := setManagedServers(document, servers); err != nil {
			return err
		}
		next.Servers = servers
	}
	if err := mergeObject(document, template, nil, &next); err != nil {
		return err
	}
	if err := writeSettingsIfChanged(home, existed, before, document); err != nil {
		return err
	}
	recorded.Settings = &next
	return writeFootprints(home, *recorded)
}

func writeSettingsIfChanged(home homeFS, existed bool, before, after map[string]json.RawMessage) error {
	if existed && sameDocument(before, after) {
		return nil
	}
	return writeSettingsObject(home, after)
}

func sameDocument(left, right map[string]json.RawMessage) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		other, present := right[key]
		if !present || !sameJSON(value, other) {
			return false
		}
	}
	return true
}

func clearManagedServers(home homeFS, recorded *footprints) ([]string, error) {
	if recorded.Settings == nil {
		return nil, nil
	}
	prev := *recorded.Settings
	document, existed, err := readSettingsObject(home)
	if err != nil {
		return nil, err
	}
	before := maps.Clone(document)
	drifted, err := undoSettings(document, prev)
	if err != nil {
		return nil, err
	}
	switch {
	case !existed:
	case len(document) == 0 && prev.Created:
		if err := home.remove(settingsRel); err != nil {
			return nil, fmt.Errorf("remove %s: %w", settingsRel, err)
		}
	default:
		if err := writeSettingsIfChanged(home, existed, before, document); err != nil {
			return nil, err
		}
	}
	recorded.Settings = nil
	return drifted, nil
}

func setManagedServers(document map[string]json.RawMessage, servers []string) error {
	if raw, present := document[managedServersKey]; present {
		if managedValueMatches(raw, servers) {
			return nil
		}
		return &SettingsKeyError{Path: settingsRel, Key: managedServersKey}
	}
	value, err := json.Marshal(servers)
	if err != nil {
		return fmt.Errorf("render %s: %w", managedServersKey, err)
	}
	document[managedServersKey] = value
	return nil
}

func undoSettings(document map[string]json.RawMessage, prev settingsFootprint) ([]string, error) {
	if err := undoServers(document, prev.Servers); err != nil {
		return nil, err
	}
	var drifted []string
	for _, owned := range prev.Owned {
		kept, err := removeOwned(document, owned.Path, owned.Value)
		if err != nil {
			return nil, err
		}
		if kept {
			drifted = append(drifted, strings.Join(owned.Path, "."))
		}
	}
	if err := removeAllow(document, prev.Allow); err != nil {
		return nil, err
	}
	return drifted, removeGroups(document, prev.Groups)
}

func undoServers(document map[string]json.RawMessage, servers []string) error {
	if len(servers) == 0 {
		return nil
	}
	raw, present := document[managedServersKey]
	if !present {
		return nil
	}
	if !managedValueMatches(raw, servers) {
		return &HandEditedError{Path: settingsRel}
	}
	delete(document, managedServersKey)
	return nil
}

func removeOwned(object map[string]json.RawMessage, path []string, value json.RawMessage) (bool, error) {
	raw, present := object[path[0]]
	if !present {
		return false, nil
	}
	if len(path) == 1 {
		if !sameJSON(raw, value) {
			return true, nil
		}
		delete(object, path[0])
		return false, nil
	}
	var kept bool
	err := editObject(object, path[0], func(nested map[string]json.RawMessage) error {
		var err error
		kept, err = removeOwned(nested, path[1:], value)
		return err
	})
	return kept, err
}

func removeAllow(document map[string]json.RawMessage, allow []string) error {
	if len(allow) == 0 {
		return nil
	}
	return editObject(document, keyPermissions, func(permissions map[string]json.RawMessage) error {
		return editArray(permissions, keyAllow, func(entries []json.RawMessage) []json.RawMessage {
			return slices.DeleteFunc(entries, func(entry json.RawMessage) bool {
				var name string
				return json.Unmarshal(entry, &name) == nil && slices.Contains(allow, name)
			})
		})
	})
}

func removeGroups(document map[string]json.RawMessage, groups []hookGroup) error {
	if len(groups) == 0 {
		return nil
	}
	return editObject(document, keyHooks, func(hooks map[string]json.RawMessage) error {
		for _, owned := range groups {
			if err := editArray(hooks, owned.Event, func(list []json.RawMessage) []json.RawMessage {
				return slices.DeleteFunc(list, func(item json.RawMessage) bool {
					return sameJSON(item, owned.Group)
				})
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func editObject(object map[string]json.RawMessage, key string, edit func(map[string]json.RawMessage) error) error {
	raw, present := object[key]
	if !present {
		return nil
	}
	nested, ok := decodeObject(raw)
	if !ok {
		return nil
	}
	if err := edit(nested); err != nil {
		return err
	}
	if len(nested) == 0 {
		delete(object, key)
		return nil
	}
	encoded, err := json.Marshal(nested)
	if err != nil {
		return fmt.Errorf("render %s: %w", key, err)
	}
	object[key] = encoded
	return nil
}

func editArray(object map[string]json.RawMessage, key string, edit func([]json.RawMessage) []json.RawMessage) error {
	raw, present := object[key]
	if !present {
		return nil
	}
	var list []json.RawMessage
	if err := json.Unmarshal(raw, &list); err != nil {
		return fmt.Errorf("parse %s: %w", key, RedactJSONError(err))
	}
	list = edit(list)
	if len(list) == 0 {
		delete(object, key)
		return nil
	}
	encoded, err := json.Marshal(list)
	if err != nil {
		return fmt.Errorf("render %s: %w", key, err)
	}
	object[key] = encoded
	return nil
}

func mergeObject(target, template map[string]json.RawMessage, path []string, next *settingsFootprint) error {
	for _, key := range slices.Sorted(maps.Keys(template)) {
		childPath := append(slices.Clone(path), key)
		value := template[key]
		var err error
		switch {
		case slices.Equal(childPath, []string{keyHooks}):
			err = mergeHooks(target, value, next)
		case slices.Equal(childPath, []string{keyPermissions, keyAllow}):
			err = mergeAllow(target, value, childPath, next)
		default:
			err = mergeValue(target, key, childPath, value, next)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func mergeValue(target map[string]json.RawMessage, key string, path []string, value json.RawMessage, next *settingsFootprint) error {
	raw, present := target[key]
	if !present {
		if _, isObject := decodeObject(value); !isObject {
			target[key] = value
			next.Owned = append(next.Owned, ownedSetting{Path: path, Value: value})
			return nil
		}
		raw = json.RawMessage("{}")
	}
	if sameJSON(raw, value) {
		return nil
	}
	nested, isObject := decodeObject(raw)
	templateNested, templateIsObject := decodeObject(value)
	if !isObject || !templateIsObject {
		return &SettingsKeyError{Path: settingsRel, Key: strings.Join(path, ".")}
	}
	if err := mergeObject(nested, templateNested, path, next); err != nil {
		return err
	}
	if len(nested) == 0 {
		return nil
	}
	encoded, err := json.Marshal(nested)
	if err != nil {
		return fmt.Errorf("render %s: %w", strings.Join(path, "."), err)
	}
	target[key] = encoded
	return nil
}

func mergeAllow(target map[string]json.RawMessage, value json.RawMessage, path []string, next *settingsFootprint) error {
	joined := strings.Join(path, ".")
	raw, present := target[keyAllow]
	if !present {
		target[keyAllow] = value
		next.Owned = append(next.Owned, ownedSetting{Path: path, Value: value})
		return nil
	}
	if sameJSON(raw, value) {
		return nil
	}
	var have, want []string
	if err := json.Unmarshal(raw, &have); err != nil {
		return &SettingsKeyError{Path: settingsRel, Key: joined}
	}
	if err := json.Unmarshal(value, &want); err != nil {
		return fmt.Errorf("render %s: %w", joined, err)
	}
	for _, entry := range want {
		if slices.Contains(have, entry) {
			continue
		}
		have = append(have, entry)
		next.Allow = append(next.Allow, entry)
	}
	encoded, err := json.Marshal(have)
	if err != nil {
		return fmt.Errorf("render %s: %w", joined, err)
	}
	target[keyAllow] = encoded
	return nil
}

func mergeHooks(target map[string]json.RawMessage, value json.RawMessage, next *settingsFootprint) error {
	var templateEvents map[string][]json.RawMessage
	if err := json.Unmarshal(value, &templateEvents); err != nil {
		return fmt.Errorf("render %s: %w", keyHooks, err)
	}
	hooks, err := existingHooks(target)
	if err != nil {
		return err
	}
	for _, event := range slices.Sorted(maps.Keys(templateEvents)) {
		if mergeErr := mergeEvent(hooks, event, templateEvents[event], next); mergeErr != nil {
			return mergeErr
		}
	}
	if len(hooks) == 0 {
		return nil
	}
	encoded, err := json.Marshal(hooks)
	if err != nil {
		return fmt.Errorf("render %s: %w", keyHooks, err)
	}
	target[keyHooks] = encoded
	return nil
}

func existingHooks(target map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	raw, present := target[keyHooks]
	if !present {
		return make(map[string]json.RawMessage), nil
	}
	hooks, isObject := decodeObject(raw)
	if !isObject {
		return nil, &SettingsKeyError{Path: settingsRel, Key: keyHooks}
	}
	return hooks, nil
}

func mergeEvent(hooks map[string]json.RawMessage, event string, groups []json.RawMessage, next *settingsFootprint) error {
	var list []json.RawMessage
	if raw, present := hooks[event]; present {
		if err := json.Unmarshal(raw, &list); err != nil {
			return &SettingsKeyError{Path: settingsRel, Key: keyHooks + "." + event}
		}
	}
	for _, group := range groups {
		if containsJSON(list, group) {
			continue
		}
		list = append(list, group)
		next.Groups = append(next.Groups, hookGroup{Event: event, Group: group})
	}
	encoded, err := json.Marshal(list)
	if err != nil {
		return fmt.Errorf("render %s: %w", keyHooks, err)
	}
	hooks[event] = encoded
	return nil
}

// StagedAgent is the settings document a staged agent carries to the host it applies on.
type StagedAgent struct {
	Settings json.RawMessage `json:"settings"`
}

// StagedAgentFiles lists the files a staged agent materialization keeps out of its archive, since ApplyStagedAgent applies them to the worktree.
func StagedAgentFiles() []string {
	return []string{settingsRel, footprintFile}
}

// StagedAgentPayload reads the settings of a staged agent materialization, for ApplyStagedAgent on the worktree it is shipped to.
func StagedAgentPayload(stage string) ([]byte, error) {
	var payload StagedAgent
	err := withHome(stage, func(home homeFS) error {
		raw, err := home.read(settingsRel)
		if err != nil {
			return fmt.Errorf("read %s: %w", settingsRel, err)
		}
		payload.Settings = raw
		return nil
	})
	if err != nil {
		return nil, err
	}
	return encodeJSON(payload)
}

// ApplyStagedAgent merges the settings of a staged agent materialization into the worktree's own settings file, refusing what ProvisionMCP refuses.
func ApplyStagedAgent(ctx context.Context, worktree string, payload []byte) error {
	var staged StagedAgent
	if err := json.Unmarshal(payload, &staged); err != nil {
		return fmt.Errorf("parse staged agent: %w", RedactJSONError(err))
	}
	document, err := decodeSettingsObject(staged.Settings)
	if err != nil {
		return err
	}
	var servers []string
	if raw, present := document[managedServersKey]; present {
		if err := json.Unmarshal(raw, &servers); err != nil {
			return fmt.Errorf("parse %s: %w", managedServersKey, RedactJSONError(err))
		}
		delete(document, managedServersKey)
	}
	if err := refuseTrackedFiles(ctx, worktree); err != nil {
		return err
	}
	return withHome(worktree, func(home homeFS) error {
		if err := checkFootprints(home, providerRels(), nil); err != nil {
			return err
		}
		recorded, err := readFootprints(home)
		if err != nil {
			return err
		}
		return writeSettingsPlan(home, &recorded, servers, document)
	})
}
