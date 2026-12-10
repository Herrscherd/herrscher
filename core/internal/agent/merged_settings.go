package agent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type settingAt struct {
	Path  []string        `json:"path"`
	Value json.RawMessage `json:"value"`
}

type mergedFootprint struct {
	Created bool        `json:"created"`
	Owned   []settingAt `json:"owned,omitempty"`
	Items   []settingAt `json:"items,omitempty"`
}

type legacyGroup struct {
	Event string          `json:"event"`
	Group json.RawMessage `json:"group"`
}

type legacySettings struct {
	Created bool          `json:"created"`
	Servers []string      `json:"servers,omitempty"`
	Owned   []settingAt   `json:"owned,omitempty"`
	Allow   []string      `json:"allow,omitempty"`
	Groups  []legacyGroup `json:"groups,omitempty"`
}

func (l legacySettings) footprint() (mergedFootprint, error) {
	converted := mergedFootprint{Created: l.Created, Owned: l.Owned}
	if len(l.Servers) > 0 {
		value, err := json.Marshal(l.Servers)
		if err != nil {
			return mergedFootprint{}, err
		}
		converted.Owned = append(converted.Owned, settingAt{Path: []string{"enabledMcpjsonServers"}, Value: value})
	}
	for _, allowed := range l.Allow {
		value, err := json.Marshal(allowed)
		if err != nil {
			return mergedFootprint{}, err
		}
		converted.Items = append(converted.Items, settingAt{Path: []string{"permissions", "allow"}, Value: value})
	}
	for _, owned := range l.Groups {
		converted.Items = append(converted.Items, settingAt{Path: []string{"hooks", owned.Event}, Value: owned.Group})
	}
	return converted, nil
}

// SettingsFormatError reports a settings file that is not a JSON object, into which Herrscher refuses to merge.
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

type jsonObject map[string]json.RawMessage

func decodeObject(raw []byte) (jsonObject, bool) {
	var object jsonObject
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return nil, false
	}
	return object, true
}

func decodeSettings(rel string, raw []byte) (jsonObject, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return make(jsonObject), nil
	}
	document, ok := decodeObject(raw)
	if !ok {
		return nil, &SettingsFormatError{Path: rel}
	}
	return document, nil
}

type settingsPlan struct {
	rel      string
	existed  bool
	before   jsonObject
	document jsonObject
	next     mergedFootprint
}

func planMerges(home homeFS, recorded footprints, merged []contracts.MergedFile, files []providerFile) ([]settingsPlan, error) {
	var plans []settingsPlan
	for _, file := range merged {
		idx := slices.IndexFunc(files, func(generated providerFile) bool { return generated.rel == file.Path })
		prev, known := recorded.Merged[file.Path]
		if idx < 0 && !known {
			continue
		}
		template := make(jsonObject)
		if idx >= 0 {
			var err error
			if template, err = decodeSettings(file.Path, files[idx].content); err != nil {
				return nil, err
			}
		}
		plan, err := planMerge(home, file, prev, template)
		if err != nil {
			return nil, err
		}
		plans = append(plans, plan)
	}
	return plans, nil
}

func planMerge(home homeFS, file contracts.MergedFile, prev mergedFootprint, template jsonObject) (settingsPlan, error) {
	raw, err := home.read(file.Path)
	existed := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return settingsPlan{}, fmt.Errorf("read %s: %w", file.Path, err)
	}
	document, err := decodeSettings(file.Path, raw)
	if err != nil {
		return settingsPlan{}, err
	}
	plan := settingsPlan{rel: file.Path, existed: existed, before: maps.Clone(document), document: document}
	if err := undoMerge(document, prev); err != nil {
		return settingsPlan{}, err
	}
	if err := replaceApprovalHooks(document, template); err != nil {
		return settingsPlan{}, err
	}
	merge := settingsMerge{file: file, next: mergedFootprint{Created: !existed || prev.Created}}
	if err := merge.object(document, template, nil); err != nil {
		return settingsPlan{}, err
	}
	plan.next = merge.next
	return plan, nil
}

func (p settingsPlan) apply(home homeFS) error {
	switch {
	case len(p.document) == 0 && p.next.Created:
		if err := home.remove(p.rel); err != nil {
			return fmt.Errorf("remove %s: %w", p.rel, err)
		}
		return nil
	case p.existed && sameObject(p.before, p.document):
		return nil
	}
	out, err := encodeJSON(p.document)
	if err != nil {
		return fmt.Errorf("render %s: %w", p.rel, err)
	}
	if err := home.write(p.rel, out, fileMode); err != nil {
		return fmt.Errorf("write %s: %w", p.rel, err)
	}
	return nil
}

func applyMerges(home homeFS, plans []settingsPlan) error {
	if len(plans) == 0 {
		return nil
	}
	for idx := range plans {
		if err := plans[idx].apply(home); err != nil {
			return err
		}
	}
	recorded, err := readFootprints(home)
	if err != nil {
		return err
	}
	for idx := range plans {
		recorded.Settings = nil
		recorded.Merged[plans[idx].rel] = plans[idx].next
		if len(plans[idx].document) == 0 && plans[idx].next.Created {
			delete(recorded.Merged, plans[idx].rel)
		}
	}
	return writeFootprints(home, recorded)
}

type settingsMerge struct {
	file contracts.MergedFile
	next mergedFootprint
}

func (m *settingsMerge) object(target, template jsonObject, path []string) error {
	for _, key := range slices.Sorted(maps.Keys(template)) {
		childPath := append(slices.Clone(path), key)
		if err := m.value(target, template[key], childPath); err != nil {
			return err
		}
	}
	return nil
}

func (m *settingsMerge) value(target jsonObject, value json.RawMessage, path []string) error {
	key := path[len(path)-1]
	if list, isList := decodeList(value); isList && m.unites(path) {
		return m.list(target, list, path)
	}
	raw, present := target[key]
	templateObject, isObject := decodeObject(value)
	if !present && !isObject {
		target[key] = value
		m.next.Owned = append(m.next.Owned, settingAt{Path: path, Value: value})
		return nil
	}
	if !present {
		raw = json.RawMessage("{}")
	}
	if sameJSON(raw, value) {
		return nil
	}
	existing, wasObject := decodeObject(raw)
	if !isObject || !wasObject {
		return m.conflict(path)
	}
	if err := m.object(existing, templateObject, path); err != nil {
		return err
	}
	if len(existing) == 0 {
		return nil
	}
	return store(target, key, existing)
}

func (m *settingsMerge) unites(path []string) bool {
	dotted := strings.Join(path, ".")
	return slices.ContainsFunc(m.file.Lists, func(listed string) bool {
		return dotted == listed || strings.HasPrefix(dotted, listed+".")
	})
}

func (m *settingsMerge) list(target jsonObject, added []json.RawMessage, path []string) error {
	key := path[len(path)-1]
	raw, present := target[key]
	var list []json.RawMessage
	if present {
		var isList bool
		if list, isList = decodeList(raw); !isList {
			return m.conflict(path)
		}
	}
	for _, item := range added {
		if containsJSON(list, item) {
			continue
		}
		list = append(list, item)
		m.next.Items = append(m.next.Items, settingAt{Path: path, Value: item})
	}
	if len(list) == 0 && !present {
		return nil
	}
	return store(target, key, list)
}

func (m *settingsMerge) conflict(path []string) error {
	return &SettingsKeyError{Path: m.file.Path, Key: strings.Join(path, ".")}
}

func undoMerge(document jsonObject, prev mergedFootprint) error {
	for _, owned := range prev.Owned {
		if err := editParent(document, owned.Path, func(parent jsonObject, key string) error {
			if raw, present := parent[key]; present && sameJSON(raw, owned.Value) {
				delete(parent, key)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	for _, added := range prev.Items {
		if err := editParent(document, added.Path, func(parent jsonObject, key string) error {
			return withoutItem(parent, key, added.Value)
		}); err != nil {
			return err
		}
	}
	return nil
}

func editParent(object jsonObject, path []string, edit func(parent jsonObject, key string) error) error {
	if len(path) == 0 {
		return nil
	}
	key := path[0]
	if len(path) == 1 {
		return edit(object, key)
	}
	nested, isObject := decodeObject(object[key])
	if !isObject {
		return nil
	}
	if err := editParent(nested, path[1:], edit); err != nil {
		return err
	}
	if len(nested) == 0 {
		delete(object, key)
		return nil
	}
	return store(object, key, nested)
}

func withoutItem(parent jsonObject, key string, item json.RawMessage) error {
	list, isList := decodeList(parent[key])
	if !isList {
		return nil
	}
	kept := slices.DeleteFunc(list, func(held json.RawMessage) bool { return sameJSON(held, item) })
	if len(kept) == 0 {
		delete(parent, key)
		return nil
	}
	return store(parent, key, kept)
}

func store(object jsonObject, key string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("render %s: %w", key, err)
	}
	object[key] = encoded
	return nil
}

func decodeList(raw json.RawMessage) ([]json.RawMessage, bool) {
	var list []json.RawMessage
	if err := json.Unmarshal(raw, &list); err != nil || list == nil {
		return nil, false
	}
	return list, true
}

func containsJSON(list []json.RawMessage, value json.RawMessage) bool {
	return slices.ContainsFunc(list, func(item json.RawMessage) bool { return sameJSON(item, value) })
}

func sameJSON(left, right []byte) bool {
	var compactLeft, compactRight bytes.Buffer
	if json.Compact(&compactLeft, left) != nil || json.Compact(&compactRight, right) != nil {
		return false
	}
	return bytes.Equal(compactLeft.Bytes(), compactRight.Bytes())
}

func sameObject(left, right jsonObject) bool {
	return maps.EqualFunc(left, right, func(one, other json.RawMessage) bool { return sameJSON(one, other) })
}

// SettingsMerge is the merge of staged settings files into the worktree they are shipped to, planned before any of them is written.
type SettingsMerge struct {
	worktree string
	plans    []settingsPlan
}

// PlanStagedSettings plans the merge of the staged files that backends share with the repository into the worktree's own, and refuses one it cannot merge.
func PlanStagedSettings(worktree string, staged map[string][]byte) (SettingsMerge, error) {
	planned := SettingsMerge{worktree: worktree}
	files := make([]providerFile, 0, len(staged))
	for rel, content := range staged {
		files = append(files, providerFile{rel: rel, content: content})
	}
	err := withHome(worktree, func(home homeFS) error {
		merged := mergedFiles()
		recorded, err := readMergeFootprints(home, merged)
		if err != nil {
			return err
		}
		planned.plans, err = planMerges(home, recorded, merged, files)
		return err
	})
	return planned, err
}

// Apply writes the planned settings files.
func (m SettingsMerge) Apply() error {
	return withHome(m.worktree, func(home homeFS) error { return applyMerges(home, m.plans) })
}

// IsSharedSettings reports whether rel is a settings file a backend shares with the repository, which is merged rather than replaced.
func IsSharedSettings(rel string) bool {
	return slices.ContainsFunc(mergedFiles(), func(file contracts.MergedFile) bool { return file.Path == rel })
}

func readMergeFootprints(home homeFS, merged []contracts.MergedFile) (footprints, error) {
	recorded, err := readFootprints(home)
	if err != nil || recorded.Settings == nil || len(merged) == 0 {
		return recorded, err
	}
	converted, err := recorded.Settings.footprint()
	if err != nil {
		return footprints{}, err
	}
	recorded.Merged[merged[0].Path] = converted
	return recorded, nil
}
