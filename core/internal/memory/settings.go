package memory

import (
	"context"
	"fmt"
)

// MaxRecallItems is the most memories a turn may recall when the host sets their number.
const MaxRecallItems = 50

// RecallSettings are the recall settings of the host, applied to the turns of every agent. Items is how many memories a turn recalls and Tokens the budget of its memory block, in estimated tokens. A zero field leaves that setting unset.
type RecallSettings struct {
	Items  int
	Tokens int
}

// SettingsStore keeps the recall settings of the host. Change applies edit to the settings as they are kept and saves the result, one caller at a time.
type SettingsStore interface {
	Read() (RecallSettings, error)
	Change(ctx context.Context, edit func(*RecallSettings)) error
}

// SettingsError reports a recall settings file that cannot be read or does not parse, and names it.
type SettingsError struct {
	Path string
	Err  error
}

func (e *SettingsError) Error() string {
	return fmt.Sprintf("memory recall settings %s: %v", e.Path, e.Err)
}

func (e *SettingsError) Unwrap() error { return e.Err }
