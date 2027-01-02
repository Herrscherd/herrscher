package recallfile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const settingsFileName = "memory-recall-settings.json"

var (
	errNegativeSetting = errors.New("recall settings must not be negative")
	errTrailingData    = errors.New("data after the recall settings object")
)

// SettingsFile is the file of the recall settings of the host. The zero SettingsFile keeps nothing.
type SettingsFile struct {
	path string
}

type storedSettings struct {
	Items        int `json:"items,omitempty"`
	BudgetTokens int `json:"budgetTokens,omitempty"`
}

// SettingsBeside returns the settings file that lies next to the state file at statePath, and the zero SettingsFile without one.
func SettingsBeside(statePath string) SettingsFile {
	if statePath == "" {
		return SettingsFile{}
	}
	return SettingsFile{path: filepath.Join(filepath.Dir(statePath), settingsFileName)}
}

// Path is where the settings file lies.
func (f SettingsFile) Path() string { return f.path }

// Read returns the settings of the file, none when it does not exist. A file that cannot be read or holds an unknown field, a negative value or data after its object is a *memory.SettingsError.
func (f SettingsFile) Read() (memory.RecallSettings, error) {
	if f.path == "" {
		return memory.RecallSettings{}, nil
	}
	raw, err := os.ReadFile(filepath.Clean(f.path))
	if errors.Is(err, fs.ErrNotExist) {
		return memory.RecallSettings{}, nil
	}
	if err != nil {
		return memory.RecallSettings{}, &memory.SettingsError{Path: f.path, Err: err}
	}
	kept, err := decodeSettings(raw)
	if err != nil {
		return memory.RecallSettings{}, &memory.SettingsError{Path: f.path, Err: err}
	}
	return kept, nil
}

// Change applies edit to the settings of the file under its lock and writes the result. A file that cannot be read is left as it is, and a file with no path is not written.
func (f SettingsFile) Change(ctx context.Context, edit func(*memory.RecallSettings)) error {
	if f.path == "" {
		return fs.ErrInvalid
	}
	release, err := lockBeside(ctx, f.path)
	if err != nil {
		return err
	}
	defer release()
	settings, err := f.Read()
	if err != nil {
		return err
	}
	edit(&settings)
	raw, err := json.Marshal(storedSettings{Items: settings.Items, BudgetTokens: settings.Tokens})
	if err != nil {
		return err
	}
	return atomicfile.Write(f.path, raw, fileMode)
}

func decodeSettings(raw []byte) (memory.RecallSettings, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var kept storedSettings
	if err := decoder.Decode(&kept); err != nil {
		return memory.RecallSettings{}, err
	}
	if trailing := decoder.Decode(new(struct{})); !errors.Is(trailing, io.EOF) {
		return memory.RecallSettings{}, errTrailingData
	}
	if kept.Items < 0 || kept.BudgetTokens < 0 {
		return memory.RecallSettings{}, errNegativeSetting
	}
	return memory.RecallSettings{Items: kept.Items, Tokens: kept.BudgetTokens}, nil
}
