package schedule

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// NotFoundError reports a reference to a schedule that does not exist.
type NotFoundError struct {
	Name string
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("no schedule named %q", e.Name)
}

// Notice returns the shared notice naming the missing schedule.
func (e *NotFoundError) Notice() contracts.Notice {
	return clitext.NamedNotice(contracts.CodeScheduleNotFound, e.Name)
}

// ExistsError reports an attempt to add a schedule whose name is already taken.
type ExistsError struct {
	Name string
}

func (e *ExistsError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the sentence of the refusal in lang.
func (e *ExistsError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.HostScheduleExists, clitext.Params{clitext.ParamName: e.Name})
}
