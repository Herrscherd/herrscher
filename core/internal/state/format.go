package state

import (
	"encoding/json"
	"fmt"
)

// CurrentFormat is the version of the state file this build reads and writes.
const CurrentFormat = 1

// IncompatibleFormatError reports a state file whose format is not the one this build reads, older or newer.
type IncompatibleFormatError struct {
	Path      string
	Found     int
	Supported int
}

func (e *IncompatibleFormatError) Error() string {
	return fmt.Sprintf("state file %s has format %d, this build reads format %d", e.Path, e.Found, e.Supported)
}

func (s *State) decode(buf []byte) error {
	s.Format = 0
	var file struct {
		*State

		Sessions []json.RawMessage `json:"sessions"`
	}
	file.State = s
	if err := json.Unmarshal(buf, &file); err != nil {
		return err
	}
	if err := s.decodeSessions(file.Sessions); err != nil {
		return err
	}
	if s.Format != CurrentFormat {
		return &IncompatibleFormatError{Path: s.path, Found: s.Format, Supported: CurrentFormat}
	}
	return nil
}

func (s *State) decodeSessions(raws []json.RawMessage) error {
	if raws == nil {
		return nil
	}
	sessions := make([]Session, len(raws))
	for idx, raw := range raws {
		if err := decodeSession(raw, s.logger(), &sessions[idx]); err != nil {
			return err
		}
	}
	s.Sessions = sessions
	return nil
}

func (s *State) encodeLocked() ([]byte, error) {
	s.Format = CurrentFormat
	return json.MarshalIndent(s, "", "  ")
}

// Path returns the file this state is bound to.
func (s *State) Path() string { return s.path }
