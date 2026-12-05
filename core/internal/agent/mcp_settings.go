package agent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
)

const managedServersKey = "enabledMcpjsonServers"

type settingsFootprint struct {
	Created bool     `json:"created"`
	Servers []string `json:"servers"`
}

// SettingsFormatError reports a Claude settings file that is not a JSON object, into which Herrscher refuses to merge.
type SettingsFormatError struct {
	Path string
}

func (e *SettingsFormatError) Error() string {
	return e.Path + " is not a JSON object, refusing to merge the MCP approval into it"
}

// SettingsKeyError reports a settings key Herrscher manages that the settings file already sets without any footprint of a generation.
type SettingsKeyError struct {
	Path string
	Key  string
}

func (e *SettingsKeyError) Error() string {
	return e.Path + " already sets " + e.Key + " without Herrscher, refusing to overwrite it"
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

func managedValueMatches(raw json.RawMessage, servers []string) bool {
	var listed []string
	return json.Unmarshal(raw, &listed) == nil && slices.Equal(listed, servers)
}

func withManagedServers(settings []byte, names []string) ([]byte, error) {
	document, err := decodeSettingsObject(settings)
	if err != nil {
		return nil, err
	}
	value, err := json.Marshal(names)
	if err != nil {
		return nil, fmt.Errorf("render %s: %w", managedServersKey, err)
	}
	document[managedServersKey] = value
	return encodeJSON(document)
}

func writeManagedServers(home homeFS, recorded footprints, names []string) error {
	document, existed, err := readSettingsObject(home)
	if err != nil {
		return err
	}
	raw, present := document[managedServersKey]
	switch {
	case recorded.Settings != nil:
		if !present || !managedValueMatches(raw, recorded.Settings.Servers) {
			return &HandEditedError{Path: settingsRel}
		}
	case present:
		return &SettingsKeyError{Path: settingsRel, Key: managedServersKey}
	}
	created := !existed || recorded.Settings != nil && recorded.Settings.Created
	value, err := json.Marshal(names)
	if err != nil {
		return fmt.Errorf("render %s: %w", managedServersKey, err)
	}
	document[managedServersKey] = value
	if err := writeSettingsObject(home, document); err != nil {
		return err
	}
	recorded.Settings = &settingsFootprint{Created: created, Servers: names}
	return writeFootprints(home, recorded)
}

func clearManagedServers(home homeFS, recorded *footprints) error {
	if recorded.Settings == nil {
		return nil
	}
	managed := recorded.Settings
	document, existed, err := readSettingsObject(home)
	if err != nil {
		return err
	}
	if raw, present := document[managedServersKey]; present {
		if !managedValueMatches(raw, managed.Servers) {
			return &HandEditedError{Path: settingsRel}
		}
		delete(document, managedServersKey)
	}
	switch {
	case !existed:
	case len(document) == 0 && managed.Created:
		if err := home.remove(settingsRel); err != nil {
			return fmt.Errorf("remove %s: %w", settingsRel, err)
		}
	default:
		if err := writeSettingsObject(home, document); err != nil {
			return err
		}
	}
	recorded.Settings = nil
	return nil
}
