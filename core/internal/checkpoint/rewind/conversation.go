package rewind

import (
	"github.com/Herrscherd/herrscher/core/internal/checkpoint"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
)

const noPosition = "none"

func holdsConversation(entry checkpoint.Entry) bool {
	return entry.Conversation != "" && entry.Conversation != noPosition
}

func (d *Desk) position(session Session) string {
	conversations, err := d.needs.Conversations(session)
	if err != nil {
		return noPosition
	}
	position, err := conversations.Position(session.Dir, session.ResumeToken)
	if err != nil {
		return noPosition
	}
	return position
}

func (d *Desk) carry(source Session, entry checkpoint.Entry, target string) (string, error) {
	conversations, err := d.needs.Conversations(source)
	if err != nil {
		return "", err
	}
	token, err := conversation.NewToken()
	if err != nil {
		return "", err
	}
	return conversations.Fork(source.Dir, source.ResumeToken, entry.Conversation, target, token)
}
