package cli

import (
	"encoding/json"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// Rendered is a result whose JSON form is value and whose text form is computed by text at render time.
func Rendered(value any, text func(*clitext.Messages, i18n.Language) (string, error)) contracts.Result {
	return contracts.DataResult(rendered{value: value, text: text})
}

// JSONText is a result whose text form is its JSON form.
func JSONText(value any) contracts.Result {
	return Rendered(value, func(*clitext.Messages, i18n.Language) (string, error) {
		encoded, err := json.Marshal(value)
		return string(encoded), err
	})
}

// Rows returns rows as a non-nil slice, so that an empty listing is encoded as [].
func Rows[Item any](rows []Item) []Item {
	if rows == nil {
		return []Item{}
	}
	return rows
}

// ListLimit is how many rows a listing shows when its caller sets no limit.
const ListLimit = 50

// Limit returns the number of rows that param asks for, and fallback when it holds no positive number.
func Limit(input command.Input, param string, fallback int) int {
	if asked, err := strconv.Atoi(input.Get(param)); err == nil && asked > 0 {
		return asked
	}
	return fallback
}

type rendered struct {
	value any
	text  func(*clitext.Messages, i18n.Language) (string, error)
}

func (r rendered) MarshalJSON() ([]byte, error) {
	return json.Marshal(r.value)
}

func (r rendered) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	return r.text(messages, lang)
}
