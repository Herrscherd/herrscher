package state

import (
	"encoding/json"
)

func (s *State) decode(buf []byte) error {
	var file struct {
		*State

		Sessions []json.RawMessage `json:"sessions"`
	}
	file.State = s
	if err := json.Unmarshal(buf, &file); err != nil {
		return err
	}
	return s.decodeSessions(file.Sessions)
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
	return json.MarshalIndent(s, "", "  ")
}

// Path returns the file this state is bound to, and nothing for a nil State.
func (s *State) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}
