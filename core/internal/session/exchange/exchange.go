// Package exchange says which session sent a message to another one, and why.
package exchange

// Genre names the kind of an exchange between a session and one of its sub-agents.
type Genre string

// The genres recorded on what crosses between a session and its sub-agents.
const (
	Brief   Genre = "consigne"
	Report  Genre = "compte_rendu"
	Merge   Genre = "fusion"
	Message Genre = "message"
)

// Exchange is the sender of a message that comes from another session. The zero value is a message a person wrote.
type Exchange struct {
	From  string
	Genre Genre
}

// FromSession reports whether another session sent the message.
func (e Exchange) FromSession() bool {
	return e.From != ""
}
