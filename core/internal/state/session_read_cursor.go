package state

import (
	"fmt"
	"slices"
)

// ReadCursor is the last message a session has read from one channel of a gateway it follows.
type ReadCursor struct {
	Gateway string `json:"gateway"`
	Channel string `json:"channel"`
	Message string `json:"message"`
}

// ReadCursor returns the message a session last read from channel of gateway, and false when none is kept.
func (s *State) ReadCursor(session, gateway, channel string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(session)
	if !ok {
		return "", false
	}
	cursor := ReadCursor{Gateway: gateway, Channel: channel}
	if at := slices.IndexFunc(s.Sessions[idx].ReadCursors, cursor.sameChannel); at >= 0 {
		return s.Sessions[idx].ReadCursors[at].Message, true
	}
	return "", false
}

// SetReadCursor records message as read from channel of gateway, and reports false without writing when no bound gateway of the session reads that channel.
func (s *State) SetReadCursor(session, gateway, channel, message string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(session)
	if !ok {
		return false, fmt.Errorf("%w: %q", errNoSession, session)
	}
	sess := &s.Sessions[idx]
	if !sess.readsChannel(gateway, channel) {
		return false, nil
	}
	previous := slices.Clone(sess.ReadCursors)
	next := ReadCursor{Gateway: gateway, Channel: channel, Message: message}
	if slices.Contains(previous, next) {
		return true, nil
	}
	sess.ReadCursors = withReadCursor(previous, next)
	return true, s.saveOrRevertLocked(func() {
		if idx, ok := s.sessionIndexLocked(session); ok {
			s.Sessions[idx].ReadCursors = previous
		}
	})
}

func (s Session) readsChannel(gateway, channel string) bool {
	return channel != "" && slices.Contains(s.Gateways, gateway) && channel == s.pinnedChannel(gateway)
}

func (s Session) pinnedChannel(gateway string) string {
	if salon := s.Salons[gateway]; salon != "" {
		return salon
	}
	return s.ChannelID
}

func liveReadCursors(sess *Session) []ReadCursor {
	return slices.DeleteFunc(slices.Clone(sess.ReadCursors), func(cursor ReadCursor) bool {
		return !sess.readsChannel(cursor.Gateway, cursor.Channel)
	})
}

func withReadCursor(cursors []ReadCursor, next ReadCursor) []ReadCursor {
	kept := slices.DeleteFunc(slices.Clone(cursors), next.sameChannel)
	return append(kept, next)
}

func (c ReadCursor) sameChannel(other ReadCursor) bool {
	return c.Gateway == other.Gateway && c.Channel == other.Channel
}
