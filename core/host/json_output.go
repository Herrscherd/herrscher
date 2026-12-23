package host

import (
	"encoding/json"

	contracts "github.com/Herrscherd/herrscher-contracts"
	i18n "github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type jsonRows[Item any] []Item

func (r jsonRows[Item]) MarshalJSON() ([]byte, error) {
	if r == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]Item(r))
}

func (r jsonRows[Item]) RenderText(_ *clitext.Messages, _ i18n.Language) (string, error) {
	encoded, err := r.MarshalJSON()
	return string(encoded), err
}

func jsonDataResult[Item any](rows []Item) (contracts.Result, error) {
	return contracts.DataResult(jsonRows[Item](rows)), nil
}

type jsonAndText[Value any] struct {
	value Value
	text  string
}

func (v jsonAndText[Value]) MarshalJSON() ([]byte, error) {
	return json.Marshal(v.value)
}

func (v jsonAndText[Value]) RenderText(_ *clitext.Messages, _ i18n.Language) (string, error) {
	return v.text, nil
}

func jsonAndTextResult[Value any](value Value, text string) contracts.Result {
	return contracts.DataResult(jsonAndText[Value]{value: value, text: text})
}

type jsonOnly[Value any] struct {
	value Value
}

func (v jsonOnly[Value]) MarshalJSON() ([]byte, error) {
	return json.Marshal(v.value)
}

func (v jsonOnly[Value]) RenderText(_ *clitext.Messages, _ i18n.Language) (string, error) {
	encoded, err := json.Marshal(v.value)
	return string(encoded), err
}

func jsonOnlyResult[Value any](value Value) (contracts.Result, error) {
	return contracts.DataResult(jsonOnly[Value]{value: value}), nil
}
