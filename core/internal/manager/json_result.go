package manager

import (
	"encoding/json"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type deferredJSON[Value any] struct {
	build func() Value
	text  string
}

func (d deferredJSON[Value]) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.build())
}

func (d deferredJSON[Value]) RenderText(_ *clitext.Messages, _ i18n.Language) (string, error) {
	return d.text, nil
}

func lazyJSONResult[Value any](build func() Value, text string) (contracts.Result, error) {
	return contracts.DataResult(deferredJSON[Value]{build: build, text: text}), nil
}

func jsonAndTextResult[Value any](value Value, text string) (contracts.Result, error) {
	return lazyJSONResult(func() Value { return value }, text)
}
