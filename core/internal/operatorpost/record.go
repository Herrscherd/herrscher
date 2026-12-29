package operatorpost

import (
	"crypto/rand"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

// Reminder names the notice of a connector instance a post reminds the operator of.
type Reminder struct {
	Instance string
	NoticeID string
}

// Wait is the wait a post announces; when a run ends before the wait does, the next one says Code in its conversation.
type Wait struct {
	ID   string         `json:"id"`
	Lang i18n.Language  `json:"lang"`
	Code contracts.Code `json:"code"`
}

// Record is what the ledger keeps of one post; a record without a message was reserved and never sent.
type Record struct {
	Gateway      string `json:"gateway"`
	Conversation string `json:"conversation"`
	Message      string `json:"message"`
	Token        string `json:"token"`
	Abandon      Wait   `json:"abandon,omitzero"`
	Withdrawn    bool   `json:"withdrawn,omitempty"`
	Attempts     int    `json:"attempts,omitempty"`
	Instance     string `json:"instance,omitempty"`
	NoticeID     string `json:"notice,omitempty"`
}

// NewWait names a new wait, abandoned in lang with code.
func NewWait(lang i18n.Language, code contracts.Code) Wait {
	return Wait{ID: newToken(), Lang: lang, Code: code}
}

func newToken() string {
	return rand.Text()
}

type post struct {
	poster  gateway.OperatorPoster
	conv    contracts.Conversation
	id      contracts.MessageID
	token   string
	abandon Wait
}

func (p post) record() Record {
	return Record{Gateway: p.conv.Gateway, Conversation: p.conv.ID, Message: string(p.id), Token: p.token, Abandon: p.abandon}
}

func tokensOf(posts []post) []string {
	tokens := make([]string, 0, len(posts))
	for _, sent := range posts {
		tokens = append(tokens, sent.token)
	}
	return tokens
}
