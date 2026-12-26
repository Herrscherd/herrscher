package mention

import (
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// AmbiguousError reports a mention that names several children.
type AmbiguousError struct {
	Handle   string
	Children []string
}

// Error returns the refusal in English, for the log.
func (e *AmbiguousError) Error() string {
	return "mention " + strconv.Quote(e.Handle) + " names several sessions: " + quoted(e.Children)
}

// Phrase returns the refusal in the reader's language.
func (e *AmbiguousError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.MentionAmbiguous, clitext.Params{clitext.ParamName: e.Handle, clitext.ParamSessions: quoted(e.Children)})
}

// EmptyError reports a mention that no message follows.
type EmptyError struct {
	Handle string
}

// Error returns the refusal in English, for the log.
func (e *EmptyError) Error() string {
	return "mention " + strconv.Quote(e.Handle) + " carries no message"
}

// Phrase returns the refusal in the reader's language.
func (e *EmptyError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.MentionEmpty, clitext.Params{clitext.ParamName: e.Handle})
}

func quoted(names []string) string {
	marked := make([]string, len(names))
	for index, name := range names {
		marked[index] = `"` + name + `"`
	}
	return strings.Join(marked, ", ")
}
